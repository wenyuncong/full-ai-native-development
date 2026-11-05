# 契约兼容性评估模板

- 日期：YYYY-MM-DD
- 评估对象：old（当前版本）→ new（提议版本）
- 评估工具：`contracts.CheckCompatibility`（contracts/compat.go）+ 人工复核

## 1. 变更清单

| 字段/枚举/schema | 旧值 | 新值 | 机器检查结果 |
|---|---|---|---|
| 例：required 移除 payload | 必填 | 可选 | 违规（需 major） |
| 例：新增可选 traceId | 无 | string | 兼容 |

## 2. 机器检查输出（贴 CheckCompatibility 结果）

```
（此处贴违规清单；空 = 兼容）
```

## 3. 人工复核结论

- 兼容 / 需 Major / 需 Minor / 需 Patch
- 理由：
- 影响的生产者/消费者清单：

## 4. 版本号建议

- contracts/VERSION 建议：x.y.z → （规则：删除必填/改类型/删枚举 = major；加必填 = major；加可选 = minor/patch）

## 5. 审批
