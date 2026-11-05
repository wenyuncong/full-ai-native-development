# 发布治理流程（v0.1 Stable 基线）

本文定义 AI Development Kernel 从「代码变更」到「可审批发布」的治理流程与必填产物。
配套文档：《发布与版本治理.md》《全AI原生开发架构发布清单.md》；本目录模板为新增的机器可填模板。

## 1. 变更生命周期

```
Issue（模板 templates/issue.md）
  → RFC（模板 templates/rfc.md，行为/契约变更必填）
    → 契约兼容性评估（模板 templates/compatibility.md）
      → 代码 + 测试（契约语义测试、verify 三脚本）
        → 可复现构建 + SBOM/Provenance（T1-4）
          → 验收说明（每阶段一份，含证据路径）
            → 审批（不 push / 不发版由执行约束保证）
```

## 2. 每类变更的最低要求

| 变更类型 | 必填模板 | 必跑验证 | 发布门槛 |
|---|---|---|---|
| Bugfix（行为不变） | issue.md | go test ./...（受影响包） | 单测绿 |
| 行为/契约变更 | issue.md + rfc.md + compatibility.md | verify-contracts.ps1 + 契约语义测试 | 兼容性评估无 breaking 或版本号升 major |
| 安全相关 | issue.md + security-response.md | 安全回归测试 + 加固清单 | 漏洞验证通过 |
| 新增能力面/模板 | rfc.md | verify-conformance.ps1（本地口径） | 全套绿 |

## 3. 版本与兼容规则（与 contracts/compatibility.json 一致）

- Patch：仅新增可选字段/文档。
- Minor：可新增可选 schema 或可选字段；不得删除必填字段、不得改变字段类型。
- Major：删除必填字段、改变字段类型、删除枚举值（以前合法值被拒）必须升 major。
- 机器执行：`contracts.CheckCompatibility(oldSchema, newSchema)` 返回违规清单（contracts/compat.go），由契约语义测试持续 enforcement。

## 4. 本机可复现口径（无 CI 时备选）

阶段0~M4 均在隔离 worktree 内完成，采用「本机可复现」口径：

1. 固定 Go 工具链（E:\tools\go，go1.25.x，与 go.mod 的 1.25.0 匹配）。
2. 固定 GOPATH/GOCACHE 缓存目录（仓库 .gopath/.gocache）。
3. `go build -trimpath -ldflags "-buildid="` 构建发布 exe，两次构建 SHA256 一致（T1-4）。
4. 每阶段产出验收说明、补丁（可 git apply）、验证日志（真实输出）。

## 5. 发布审批检查单

- [ ] 无未授权 push/远端写入（本次执行约束：远端一个字节都不许动）
- [ ] 3 个发布 exe 可复现构建、哈希一致、SBOM/Provenance 就位
- [ ] verify 三脚本本机一致通过（或记录明确规避）
- [ ] 契约语义测试全绿（结构体对齐 / $ref 一致性 / 兼容规则 enforcement）
- [ ] 端口/监听可配置（无 8088 硬编码残留）
- [ ] 每阶段验收说明含结论、依据、残留风险、下一步
