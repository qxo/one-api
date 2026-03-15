# 模型配额管理重构说明

## 重构概述

本次重构优化了 One-API 的模型配额管理机制，实现了同时检查和消耗虚拟模型（用户请求的模型）和实际模型（映射后的模型）的配额。

## 核心改进

### 1. 新增方法

#### model/token.go

**CheckModelQuotaWithMapping(requestModel string, actualModel string) error**
- 同时检查虚拟模型和实际模型的配额
- 如果任一模型配额不足，返回错误

**ConsumeModelQuotaWithMapping(requestModel string, actualModel string, quota int64) error**
- 同时消耗虚拟模型和实际模型的配额
- 确保配额管理的一致性

**PreConsumeTokenQuotaWithMapping(tokenId int, quota int64, requestModel string, actualModel string) error**
- 预消费时同时检查虚拟模型和实际模型的配额
- 向后兼容原有方法

**PostConsumeTokenQuotaWithMapping(tokenId int, quota int64, requestModel string, actualModel string) error**
- 后消费时同时消耗虚拟模型和实际模型的配额
- 向后兼容原有方法

### 2. 修改的文件

#### middleware/distributor.go
- 在一对多映射时，检查每个实际模型的配额
- 选择第一个配额充足且可用的实际模型

#### relay/controller/helper.go
- 使用 PreConsumeTokenQuotaWithMapping 替代 PreConsumeTokenQuota
- 使用 PostConsumeTokenQuotaWithMapping 替代 PostConsumeTokenQuota

#### relay/controller/image.go
- 使用 PostConsumeTokenQuotaWithMapping 替代 PostConsumeTokenQuota

#### relay/controller/audio.go
- 设置 meta.ActualModelName
- 使用 PreConsumeTokenQuota 替代 PreConsumeTokenQuota（保持原有逻辑）

#### MODEL_MAPPING_CONFIG.md
- 添加了虚拟模型和实际模型配额管理的说明
- 添加了配额检查示例
- 添加了一对多映射配额选择示例

## 使用场景

### 场景 1：一对一映射

**配置**：
```json
{
  "gpt-4": "gpt-4-turbo-preview"
}
```
```json
{
  "gpt-4": 100000,
  "gpt-4-turbo-preview": 50000
}
```

**行为**：
- 用户请求 `gpt-4`
- ✅ 检查 `gpt-4` 配额（100000）
- ✅ 检查 `gpt-4-turbo-preview` 配额（50000）
- ✅ 实际调用 `gpt-4-turbo-preview`
- ✅ 同时扣除两个模型的配额

### 场景 2：一对多映射 + 智能选择

**配置**：
```json
{
  "gpt-4": ["gpt-4-turbo-preview", "gpt-4-0125-preview", "gpt-4-1106-preview"]
}
```
```json
{
  "gpt-4": 100000,
  "gpt-4-turbo-preview": 10000,
  "gpt-4-0125-preview": 50000
}
```

**行为**：
- 用户请求 `gpt-4`
- ✅ 检查 `gpt-4` 配额（100000）
- ❌ `gpt-4-turbo-preview` 配额已用尽（10000）
- ✅ `gpt-4-0125-preview` 配额充足（50000），选择该模型
- ✅ 同时扣除 `gpt-4` 和 `gpt-4-0125-preview` 的配额

## 优势

1. **更精确的成本控制**：可以同时限制虚拟模型和实际模型的使用量
2. **更智能的负载均衡**：一对多映射时自动选择配额充足的模型
3. **更灵活的配额管理**：支持为不同模型设置不同的配额限制
4. **向后兼容**：保留了原有的方法，不影响现有功能
5. **更好的用户体验**：自动选择可用的模型，减少用户请求失败

## 技术细节

### 配额检查流程

1. 用户请求模型（虚拟模型）
2. 系统检查虚拟模型的配额
3. 系统查找模型映射，确定实际模型
4. 系统检查实际模型的配额
5. 如果任一配额不足，拒绝请求
6. 如果配额充足，继续处理请求

### 配额消耗流程

1. 预消费阶段：检查虚拟模型和实际模型的配额
2. 执行请求
3. 后消费阶段：同时扣除虚拟模型和实际模型的配额

### 一对多映射选择流程

1. 用户请求模型（虚拟模型）
2. 系统检查虚拟模型的配额
3. 按顺序尝试每个实际模型：
   - 检查实际模型是否有可用渠道
   - 检查实际模型的配额是否充足
   - 如果满足条件，选择该模型
   - 否则，尝试下一个实际模型
4. 如果所有实际模型都不可用，拒绝请求

## 注意事项

1. **Redis 依赖**：模型配额功能需要启用 Redis 才能正常工作
2. **配额单位**：模型配额限制的单位与系统配额单位一致
3. **优先级**：渠道级别的模型映射优先于全局模型映射
4. **重置时机**：配额重置是基于 Token 的 `last_reset_time` 字段
5. **向后兼容**：所有原有的方法都保留，确保不影响现有功能

## 测试建议

1. 测试一对一映射的配额检查和消耗
2. 测试一对多映射的智能选择
3. 测试配额不足时的错误处理
4. 测试配额重置功能
5. 测试向后兼容性

## 总结

本次重构实现了更精确和智能的模型配额管理机制，同时保持了向后兼容性。通过同时检查虚拟模型和实际模型的配额，系统可以更好地控制成本，提高用户体验。