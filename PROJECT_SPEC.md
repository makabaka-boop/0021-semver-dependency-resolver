组件版本依赖解析服务 · 项目文档

一、业务目标与真实使用者
本服务面向软件发布工程师、构建平台与 DevOps 团队，用于集中登记组件包及其版本，并为每个版本声明带范围约束的依赖关系。工程师提交一份 manifest 后，服务依据严格的语义化版本比较与依赖解析，输出一个满足全部约束且冲突最少的具体版本集合，并对循环依赖、版本缺失、范围无解给出明确错误。服务同时留存版本登记与解析结果的变更记录，保证发布决策可追溯。项目计入前端配额，提供可操作页面，页面真实调用 Go API，前端代码不计入 Go 规模。

二、核心业务闭环
1) 工程师通过页面或 API 登记组件包（幂等去重）。
2) 登记某包的具体版本，并声明其依赖包及范围约束。
3) 提交 manifest（直接依赖的包名与约束集合）。
4) 服务解析：校验 manifest 结构 -> 构建依赖图 -> 收集候选版本 -> 语义化版本比较与范围过滤 -> 回溯求解与冲突最小化 -> 输出版本集合或明确错误。
5) 查询解析历史与变更留存。
6) 前端页面串联登记、提交解析、查看结果与历史，形成完整闭环。

三、实体字段与关系
Package：id、name（唯一）、created_at。
PackageVersion：id、package_id、version（严格 semver）、created_at。
DependencyDeclaration：id、version_id、dep_package_id、constraint（范围表达式）、created_at。
ResolutionRecord：id、manifest_hash（唯一）、manifest_json、status、error_code、error_message、resolved_json、created_at。
ResolutionItem：id、resolution_id、package_name、selected_version、source（direct/transitive）、created_at。
ChangeLog：id、entity_type、entity_id、action、before_json、after_json、created_at。
关系：Package 1-N PackageVersion；PackageVersion 1-N DependencyDeclaration；DependencyDeclaration N-1 Package（被依赖包）；ResolutionRecord 1-N ResolutionItem；ChangeLog 以 entity_type+entity_id 关联任意实体，登记与解析均写入。

四、状态流转与约束
Package：登记即 active，同名重复登记按幂等返回已存在记录。
PackageVersion：登记前校验（包存在、semver 合法、依赖指向已注册包、范围合法），通过后为 registered；相同包+版本+依赖内容重复登记不产生重复行。
ResolutionRecord：pending -> resolving -> success / failed。
约束：包名允许小写字母、数字、连字符与点，长度 1-128；版本严格遵循 X.Y.Z[-prerelease][+build]，构建元数据不参与优先级；范围支持 =、!=、>、>=、<、<=、^、~、~>、连字符范围与 || 或运算。
错误码：invalid_manifest、invalid_semver、invalid_package_name、invalid_constraint、package_not_found、version_missing、range_unsatisfiable、circular_dependency、conflict_unresolvable。

五、API 输入输出与错误语义
统一前缀 /api/v1，请求与响应均为 JSON，错误统一为 {error:{code,message,details}}。
POST /packages 入参 {name}，201 新建、200 已存在。
POST /packages/{name}/versions 入参 {version,dependencies:[{package,constraint}]}，201/200。
POST /resolve 入参 {manifest:{dependencies:[{package,constraint}]}}，成功 200 返回 {resolution_id,status,resolved:{package:version},conflicts:[]}；解析冲突 409，结构或校验错误 422。
GET /resolutions?limit=&cursor= 分页列表。
GET /resolutions/{id} 详情（含 items 与错误信息）。
GET /packages?limit=&cursor= 包列表。
GET /packages/{name}/versions 版本列表。
GET /healthz 返回 200 与 ok。
HTTP 语义：404 资源不存在；422 校验失败；409 业务冲突（循环依赖/范围无解/冲突不可解）；500 内部错误，且不泄露堆栈。

六、持久化与变更留存
SQLite 单文件，启用 WAL 与外键约束，启动时执行内嵌迁移（DDL 与唯一索引）。
表：packages、package_versions、dependency_declarations、resolution_records、resolution_items、change_logs。
唯一索引：packages.name；package_versions(package_id,version)；dependency_declarations(version_id,dep_package_id)；resolution_records.manifest_hash。
变更留存：版本登记与解析成功/失败均写入 change_logs，保存动作、前后 JSON 与时间；扩写阶段提供审计查询 API。所有写操作在同一事务内完成业务表与 change_logs 写入。

七、模块边界
初始核心版本模块（约 20-24 个生产 .go 文件，约 1700-2100 行非测试有效代码）：
cmd/server：入口与装配，监听 8080。
internal/config：环境变量读取。
internal/domain：实体、值对象与领域错误。
internal/semver：版本解析比较、范围约束匹配。
internal/store：SQLite 连接、迁移与各仓储。
internal/service：包、版本、解析应用服务与事务边界。
internal/resolver：依赖图、回溯解析、冲突最小化。
internal/api：路由、DTO、Handler、错误映射。
internal/audit：变更留存写入。
依赖方向：api -> service -> store/resolver/semver；domain 为纯值对象，store 不依赖 service；禁止无调用模块与空实现。

八、关键测试
（测试代码不计入规模）
semver：排序、预发布比较、构建元数据忽略。
范围匹配：^、~、连字符、||、边界与无解。
校验失败：非法包名/版本/manifest、依赖指向未登记包、范围表达式非法。
依赖解析：线性、菱形、传递依赖、循环依赖报错、版本缺失、范围无解、冲突最少选择。
幂等：重复登记包与版本不产生重复行。
API：httptest 覆盖各端点、错误码与错误体。
变更留存：登记与解析后 change_logs 存在正确记录。

九、启动冒烟与验收场景
启动冒烟：go build 通过；启动服务监听 8080；curl /healthz 返回 ok；脚本 trap 清理进程与临时 SQLite 数据。
scripts/smoke_test.sh：真实启动服务、请求 /healthz 确认成功、再执行登记与解析请求、最后 trap 清理进程与临时数据。
Dockerfile：多阶段构建，支持 linux/arm64 与 linux/amd64，EXPOSE 8080，非 root 运行。
验收场景：1) 登记 lib@1.0.0 与 app@1.0.0（依赖 lib>=1.0.0），manifest 解析得 lib@1.0.0；2) A->B、B->A 返回 circular_dependency；3) 依赖未登记包返回 version_missing；4) 依赖 >=2.0.0 但仅有 1.x 返回 range_unsatisfiable；5) 重复登记幂等；6) 前端完成登记、解析、查看历史并展示错误。

十、前端页面（前端配额）
页面：包列表与登记表单；版本登记与依赖声明编辑器；manifest 提交与解析结果树；解析历史分页；健康状态指示。
交互：前端表单即时校验，JSON manifest 编辑，结果按包展示选中版本与冲突提示，错误信息友好展示。
前端真实调用：/api/v1/packages、/api/v1/packages/{name}/versions、/api/v1/resolve、/api/v1/resolutions、/healthz。前端 HTML/CSS/JS 不计入 Go 规模。

十一、两阶段计划
初始核心版本（约 1700-2100 行非测试 Go 有效代码、20-24 个生产 .go 文件）：交付完整可运行的包/版本登记、依赖声明、semver 比较与范围匹配、依赖解析（图构建+回溯+冲突最小化）、解析历史、变更留存、健康检查、Dockerfile、smoke 脚本与基础前端。此阶段不做锁文件导出、检索、依赖覆盖与审计查询等扩展。

第一次业务扩写（约 2800-3500 行非测试 Go 有效代码、32-36 个生产 .go 文件）：通过新增真实业务能力完成，而非凑行数。新增：依赖覆盖/锁定 override 管理、锁文件生成与导出、包/版本检索分页、变更留存审计查询 API、预发布版本完整比较规则、冲突解释与修复建议。每项新增均被 API 或页面真实调用，禁止复制粘贴、空实现、无调用模块与无意义包装。

规模一致性说明：初始核心版本与第一次业务扩写的行数、文件数分别落在约定区间内，且扩写后的规模严格大于 2000 且小于 5000 行、生产 .go 文件严格大于 20 且小于 50 个，与最终验收不冲突；即便初始版本已超过 2000 行，仍须通过上述真实业务完成第一次扩写。

代码质量与规模约束：不得用重复代码、死代码、空实现、无调用模块或无意义包装凑行数；每个生产文件、类型和函数都必须服务于文档中的真实业务路径，并由 API、业务服务、后台任务或启动流程实际使用。

本阶段最终提醒：只实现初始核心版本并按上面的初始规模分多轮、小批量写文件；不要尝试在单次响应中输出整个项目，最终交付规模留到第一次业务扩写。

十二、实现状态
初始核心版本已完成（包/版本登记、semver 比较与范围匹配、依赖解析、解析历史、变更留存、健康检查、Dockerfile、smoke 脚本、基础前端）。第一次业务扩写已完成：新增依赖覆盖/锁定 override 管理（`/api/v1/overrides` CRUD）、锁文件生成与导出（`/api/v1/resolutions/{id}/lockfile`）、包/版本检索分页（`?q=`）、变更留存审计查询 API（`/api/v1/audit`）、预发布版本完整比较规则（拒绝前导零数字标识符）、冲突解释与修复建议（解析失败返回 diagnostics 与 suggestions）。上述能力均被 HTTP API 或前端页面真实调用，并有对应测试覆盖。
