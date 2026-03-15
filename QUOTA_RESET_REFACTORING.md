# 配额重置周期重构说明

## 重构概述

本次重构优化了 One-API 的配额重置周期功能，增加了每10分钟、30分钟、每小时三个新的重置策略，并实现了定时重置功能以确保配额重置生效。

## 核心改进

### 1. 新增配额重置周期

#### model/token.go

**重置周期定义**：
- `0`: 不重置
- `1`: 每10分钟重置
- `2`: 每30分钟重置
- `3`: 每小时重置
- `4`: 每日重置
- `5`: 每周重置
- `6`: 每月重置

**CheckAndResetQuota 方法更新**：
```go
func (t *Token) CheckAndResetQuota() error {
	if t.ResetInterval == 0 {
		return nil
	}
	now := helper.GetTimestamp()
	switch t.ResetInterval {
	case 1: // 10 minutes
		if now-t.LastResetTime >= 10*60 {
			return t.ResetModelQuota()
		}
	case 2: // 30 minutes
		if now-t.LastResetTime >= 30*60 {
			return t.ResetModelQuota()
		}
	case 3: // hourly
		if now-t.LastResetTime >= 60*60 {
			return t.ResetModelQuota()
		}
	case 4: // daily
		if now-t.LastResetTime >= 24*60*60 {
			return t.ResetModelQuota()
		}
	case 5: // weekly
		if now-t.LastResetTime >= 7*24*60*60 {
			return t.ResetModelQuota()
		}
	case 6: // monthly
		if now-t.LastResetTime >= 30*24*60*60 {
			return t.ResetModelQuota()
		}
	}
	return nil
}
```

### 2. 新增定时重置功能

#### model/quota_reset.go（新建文件）

**核心功能**：
- `StartQuotaResetScheduler()` - 启动配额重置定时器
- `StopQuotaResetScheduler()` - 停止配额重置定时器
- `checkAndResetAllTokensQuota()` - 检查并重置所有需要重置的 Token 配额

**定时器配置**：
- 检查频率：每分钟检查一次
- 自动重置：根据每个 Token 的重置周期自动重置配额
- 日志记录：记录每次重置操作

### 3. 更新前端界面

#### web/default/src/pages/Token/EditToken.js
- 更新配额重置周期下拉选项
- 添加新的重置周期选项（10分钟、30分钟、每小时）

#### web/default/src/locales/zh/translation.json
- 添加中文翻译：
  - `reset_interval_10min`: "每10分钟重置"
  - `reset_interval_30min`: "每30分钟重置"
  - `reset_interval_hourly`: "每小时重置"

#### web/default/src/locales/en/translation.json
- 添加英文翻译：
  - `reset_interval_10min`: "Reset Every 10 Minutes"
  - `reset_interval_30min`: "Reset Every 30 Minutes"
  - `reset_interval_hourly`: "Reset Hourly"

### 4. 启动定时器

#### main.go
- 在主程序启动时启动配额重置定时器
- 确保定时器在系统启动时自动运行

## 使用场景

### 场景 1：高频测试场景

**配置**：
- 重置周期：每10分钟
- 模型配额：`{"gpt-3.5-turbo": 10000}`

**行为**：
- 用户可以在每10分钟内使用 10000 配额
- 10分钟后配额自动重置
- 适合高频测试或短期大量使用场景

### 场景 2：短期项目场景

**配置**：
- 重置周期：每30分钟
- 模型配额：`{"gpt-4": 50000}`

**行为**：
- 用户可以在每30分钟内使用 50000 配额
- 30分钟后配额自动重置
- 适合短期项目或临时使用场景

### 场景 3：小时级限制场景

**配置**：
- 重置周期：每小时
- 模型配额：`{"claude-3-opus": 100000}`

**行为**：
- 用户可以在每小时内使用 100000 配额
- 1小时后配额自动重置
- 适合需要按小时控制成本的场景

## 技术细节

### 定时重置机制

1. **启动定时器**：
   - 系统启动时自动启动配额重置定时器
   - 定时器每分钟检查一次所有 Token

2. **检查重置条件**：
   - 遍历所有 Token
   - 检查每个 Token 的重置周期
   - 计算距离上次重置的时间

3. **执行重置**：
   - 如果满足重置条件，执行配额重置
   - 清除 Redis 中的已用配额记录
   - 更新数据库中的最后重置时间

4. **日志记录**：
   - 记录每次重置操作
   - 统计重置的 Token 数量
   - 记录错误信息

### 配额重置流程

```
用户请求配额
    ↓
检查 Token 的重置周期
    ↓
计算距离上次重置的时间
    ↓
是否满足重置条件？
    ↓ 是
重置配额（清除 Redis 记录，更新数据库）
    ↓
更新 LastResetTime
    ↓
允许使用配额
```

### 性能优化

1. **批量检查**：一次检查所有 Token，减少数据库查询
2. **定时检查**：每分钟检查一次，避免频繁查询
3. **条件过滤**：只检查需要重置的 Token（ResetInterval > 0）
4. **错误处理**：单个 Token 重置失败不影响其他 Token

## 优势

1. **更灵活的配额管理**：支持从10分钟到每月的多种重置周期
2. **自动化重置**：无需手动干预，系统自动重置配额
3. **精确控制**：可以根据实际需求选择合适的重置周期
4. **高可用性**：定时器确保配额重置功能始终生效
5. **易于监控**：详细的日志记录便于监控和调试

## 注意事项

1. **Redis 依赖**：模型配额功能需要启用 Redis 才能正常工作
2. **定时器启动**：系统启动时自动启动定时器，无需手动配置
3. **重置时机**：重置基于 Token 的 `last_reset_time` 字段
4. **向后兼容**：原有的重置周期（每日、每周、每月）继续可用
5. **日志监控**：建议监控日志中的配额重置记录

## 测试建议

1. 测试每10分钟重置功能
2. 测试每30分钟重置功能
3. 测试每小时重置功能
4. 测试定时器启动和停止
5. 测试日志记录功能
6. 测试向后兼容性

## 总结

本次重构实现了更灵活和自动化的配额重置机制，支持从10分钟到每月的多种重置周期。通过定时器确保配额重置功能始终生效，无需手动干预。同时保持了向后兼容性，不影响现有功能。