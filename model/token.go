package model

import (
	"encoding/json"
	"errors"
	"fmt"
	"strconv"
	"time"

	"gorm.io/gorm"

	"github.com/songquanpeng/one-api/common"
	"github.com/songquanpeng/one-api/common/config"
	"github.com/songquanpeng/one-api/common/helper"
	"github.com/songquanpeng/one-api/common/logger"
	"github.com/songquanpeng/one-api/common/message"
)

const (
	TokenStatusEnabled   = 1 // don't use 0, 0 is the default value!
	TokenStatusDisabled  = 2 // also don't use 0
	TokenStatusExpired   = 3
	TokenStatusExhausted = 4
)

type Token struct {
	Id             int     `json:"id"`
	UserId         int     `json:"user_id"`
	Key            string  `json:"key" gorm:"type:char(48);uniqueIndex"`
	Status         int     `json:"status" gorm:"default:1"`
	Name           string  `json:"name" gorm:"index" `
	CreatedTime    int64   `json:"created_time" gorm:"bigint"`
	AccessedTime   int64   `json:"accessed_time" gorm:"bigint"`
	ExpiredTime    int64   `json:"expired_time" gorm:"bigint;default:-1"` // -1 means never expired
	RemainQuota    int64   `json:"remain_quota" gorm:"bigint;default:0"`
	UnlimitedQuota bool    `json:"unlimited_quota" gorm:"default:false"`
	UsedQuota      int64   `json:"used_quota" gorm:"bigint;default:0"` // used quota
	Models         *string `json:"models" gorm:"type:text"`            // allowed models
	Subnet         *string `json:"subnet" gorm:"default:''"`           // allowed subnet
	ModelLimits    *string `json:"model_limits" gorm:"type:text"`      // model level quota limits
	ResetInterval  int     `json:"reset_interval" gorm:"default:0"`   // 0: no reset, 1: 10min, 2: 30min, 3: hourly, 4: daily, 5: weekly, 6: monthly
	LastResetTime  int64   `json:"last_reset_time" gorm:"bigint;default:0"` // last reset time
}

func GetAllUserTokens(userId int, startIdx int, num int, order string) ([]*Token, error) {
	var tokens []*Token
	var err error
	query := DB.Where("user_id = ?", userId)

	switch order {
	case "remain_quota":
		query = query.Order("unlimited_quota desc, remain_quota desc")
	case "used_quota":
		query = query.Order("used_quota desc")
	default:
		query = query.Order("id desc")
	}

	err = query.Limit(num).Offset(startIdx).Find(&tokens).Error
	return tokens, err
}

func SearchUserTokens(userId int, keyword string) (tokens []*Token, err error) {
	err = DB.Where("user_id = ?", userId).Where("name LIKE ?", keyword+"%").Find(&tokens).Error
	return tokens, err
}

func ValidateUserToken(key string) (token *Token, err error) {
	if key == "" {
		return nil, errors.New("未提供令牌")
	}
	token, err = CacheGetTokenByKey(key)
	if err != nil {
		logger.SysError("CacheGetTokenByKey failed: " + err.Error())
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, errors.New("无效的令牌")
		}
		return nil, errors.New("令牌验证失败")
	}
	if token.Status == TokenStatusExhausted {
		return nil, fmt.Errorf("令牌 %s（#%d）额度已用尽", token.Name, token.Id)
	} else if token.Status == TokenStatusExpired {
		return nil, errors.New("该令牌已过期")
	}
	if token.Status != TokenStatusEnabled {
		return nil, errors.New("该令牌状态不可用")
	}
	if token.ExpiredTime != -1 && token.ExpiredTime < helper.GetTimestamp() {
		if !common.RedisEnabled {
			token.Status = TokenStatusExpired
			err := token.SelectUpdate()
			if err != nil {
				logger.SysError("failed to update token status" + err.Error())
			}
		}
		return nil, errors.New("该令牌已过期")
	}
	if !token.UnlimitedQuota && token.RemainQuota <= 0 {
		if !common.RedisEnabled {
			// in this case, we can make sure the token is exhausted
			token.Status = TokenStatusExhausted
			err := token.SelectUpdate()
			if err != nil {
				logger.SysError("failed to update token status" + err.Error())
			}
		}
		return nil, errors.New("该令牌额度已用尽")
	}
	return token, nil
}

func GetTokenByIds(id int, userId int) (*Token, error) {
	if id == 0 || userId == 0 {
		return nil, errors.New("id 或 userId 为空！")
	}
	token := Token{Id: id, UserId: userId}
	var err error = nil
	err = DB.First(&token, "id = ? and user_id = ?", id, userId).Error
	return &token, err
}

func GetTokenById(id int) (*Token, error) {
	if id == 0 {
		return nil, errors.New("id 为空！")
	}
	token := Token{Id: id}
	var err error = nil
	err = DB.First(&token, "id = ?", id).Error
	return &token, err
}

func (t *Token) Insert() error {
	var err error
	err = DB.Create(t).Error
	return err
}

// Update Make sure your token's fields is completed, because this will update non-zero values
func (t *Token) Update() error {
	var err error
	err = DB.Model(t).Select("name", "status", "expired_time", "remain_quota", "unlimited_quota", "models", "subnet", "model_limits", "reset_interval").Updates(t).Error
	return err
}

func (t *Token) SelectUpdate() error {
	// This can update zero values
	return DB.Model(t).Select("accessed_time", "status").Updates(t).Error
}

func (t *Token) Delete() error {
	var err error
	err = DB.Delete(t).Error
	return err
}

func (t *Token) GetModels() string {
	if t == nil {
		return ""
	}
	if t.Models == nil {
		return ""
	}
	return *t.Models
}

func (t *Token) GetModelLimits() map[string]int64 {
	if t == nil || t.ModelLimits == nil {
		return nil
	}
	modelLimits := make(map[string]int64)
	err := json.Unmarshal([]byte(*t.ModelLimits), &modelLimits)
	if err != nil {
		logger.SysError(fmt.Sprintf("failed to unmarshal model limits: %s", err.Error()))
		return nil
	}
	return modelLimits
}

func (t *Token) GetModelUsedQuota(model string) (int64, error) {
	key := fmt.Sprintf("token:%d:model:%s:used", t.Id, model)
	if !common.RedisEnabled {
		// 如果没有启用Redis，暂时返回0
		return 0, nil
	}
	usedQuotaStr, err := common.RedisGet(key)
	if err != nil {
		return 0, nil
	}
	usedQuota, err := strconv.ParseInt(usedQuotaStr, 10, 64)
	if err != nil {
		return 0, nil
	}
	return usedQuota, nil
}

func (t *Token) CheckModelQuota(model string) error {
	modelLimits := t.GetModelLimits()
	if modelLimits == nil {
		return nil
	}
	limit, ok := modelLimits[model]
	if !ok {
		return nil
	}
	usedQuota, err := t.GetModelUsedQuota(model)
	if err != nil {
		return nil
	}
	if usedQuota >= limit {
		return fmt.Errorf("模型 %s 的配额已用尽", model)
	}
	return nil
}

func (t *Token) CheckModelQuotaWithMapping(requestModel string, actualModel string) error {
	modelLimits := t.GetModelLimits()
	if modelLimits == nil {
		return nil
	}
	
	modelsToCheck := []string{}
	if requestModel != "" {
		modelsToCheck = append(modelsToCheck, requestModel)
	}
	if actualModel != "" && actualModel != requestModel {
		modelsToCheck = append(modelsToCheck, actualModel)
	}
	
	for _, model := range modelsToCheck {
		limit, ok := modelLimits[model]
		if !ok {
			continue
		}
		usedQuota, err := t.GetModelUsedQuota(model)
		if err != nil {
			continue
		}
		if usedQuota >= limit {
			return fmt.Errorf("模型 %s 的配额已用尽", model)
		}
	}
	return nil
}

func (t *Token) ConsumeModelQuota(model string, quota int64) error {
	modelLimits := t.GetModelLimits()
	if modelLimits == nil {
		return nil
	}
	limit, ok := modelLimits[model]
	if !ok {
		return nil
	}
	key := fmt.Sprintf("token:%d:model:%s:used", t.Id, model)
	if common.RedisEnabled {
		usedQuota, err := common.RedisGet(key)
		if err != nil {
			// 键不存在，设置为0
			_ = common.RedisSet(key, "0", 24*time.Hour*31) // 保存31天
			usedQuota = "0"
		}
		usedQuotaInt, err := strconv.ParseInt(usedQuota, 10, 64)
		if err != nil {
			usedQuotaInt = 0
		}
		if usedQuotaInt+quota > limit {
			return fmt.Errorf("模型 %s 的配额不足", model)
		}
		// 增加已用配额
		_ = common.RedisIncrease(key, quota)
	}
	return nil
}

func (t *Token) ConsumeModelQuotaWithMapping(requestModel string, actualModel string, quota int64) error {
	modelLimits := t.GetModelLimits()
	if modelLimits == nil {
		return nil
	}
	
	modelsToConsume := []string{}
	if requestModel != "" {
		modelsToConsume = append(modelsToConsume, requestModel)
	}
	if actualModel != "" && actualModel != requestModel {
		modelsToConsume = append(modelsToConsume, actualModel)
	}
	
	for _, model := range modelsToConsume {
		limit, ok := modelLimits[model]
		if !ok {
			continue
		}
		key := fmt.Sprintf("token:%d:model:%s:used", t.Id, model)
		if common.RedisEnabled {
			usedQuota, err := common.RedisGet(key)
			if err != nil {
				// 键不存在，设置为0
				_ = common.RedisSet(key, "0", 24*time.Hour*31) // 保存31天
				usedQuota = "0"
			}
			usedQuotaInt, err := strconv.ParseInt(usedQuota, 10, 64)
			if err != nil {
				usedQuotaInt = 0
			}
			if usedQuotaInt+quota > limit {
				return fmt.Errorf("模型 %s 的配额不足", model)
			}
			// 增加已用配额
			_ = common.RedisIncrease(key, quota)
		}
	}
	return nil
}

func (t *Token) ResetModelQuota() error {
	modelLimits := t.GetModelLimits()
	if modelLimits == nil {
		return nil
	}
	if common.RedisEnabled {
		for model := range modelLimits {
			key := fmt.Sprintf("token:%d:model:%s:used", t.Id, model)
			_ = common.RedisDelete(key)
		}
	}
	t.LastResetTime = helper.GetTimestamp()
	return DB.Model(t).Select("last_reset_time").Updates(t).Error
}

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

func DeleteTokenById(id int, userId int) (err error) {
	// Why we need userId here? In case user want to delete other's token.
	if id == 0 || userId == 0 {
		return errors.New("id 或 userId 为空！")
	}
	token := Token{Id: id, UserId: userId}
	err = DB.Where(token).First(&token).Error
	if err != nil {
		return err
	}
	return token.Delete()
}

func IncreaseTokenQuota(id int, quota int64) (err error) {
	if quota < 0 {
		return errors.New("quota 不能为负数！")
	}
	if config.BatchUpdateEnabled {
		addNewRecord(BatchUpdateTypeTokenQuota, id, quota)
		return nil
	}
	return increaseTokenQuota(id, quota)
}

func increaseTokenQuota(id int, quota int64) (err error) {
	err = DB.Model(&Token{}).Where("id = ?", id).Updates(
		map[string]interface{}{
			"remain_quota":  gorm.Expr("remain_quota + ?", quota),
			"used_quota":    gorm.Expr("used_quota - ?", quota),
			"accessed_time": helper.GetTimestamp(),
		},
	).Error
	return err
}

func DecreaseTokenQuota(id int, quota int64) (err error) {
	if quota < 0 {
		return errors.New("quota 不能为负数！")
	}
	if config.BatchUpdateEnabled {
		addNewRecord(BatchUpdateTypeTokenQuota, id, -quota)
		return nil
	}
	return decreaseTokenQuota(id, quota)
}

func decreaseTokenQuota(id int, quota int64) (err error) {
	err = DB.Model(&Token{}).Where("id = ?", id).Updates(
		map[string]interface{}{
			"remain_quota":  gorm.Expr("remain_quota - ?", quota),
			"used_quota":    gorm.Expr("used_quota + ?", quota),
			"accessed_time": helper.GetTimestamp(),
		},
	).Error
	return err
}

func PreConsumeTokenQuota(tokenId int, quota int64, model string) (err error) {
	return PreConsumeTokenQuotaWithMapping(tokenId, quota, model, "")
}

func PreConsumeTokenQuotaWithMapping(tokenId int, quota int64, requestModel string, actualModel string) (err error) {
	if quota < 0 {
		return errors.New("quota 不能为负数！")
	}
	token, err := GetTokenById(tokenId)
	if err != nil {
		return err
	}
	_ = token.CheckAndResetQuota()
	err = token.CheckModelQuotaWithMapping(requestModel, actualModel)
	if err != nil {
		return err
	}
	if !token.UnlimitedQuota && token.RemainQuota < quota {
		return errors.New("令牌额度不足")
	}
	userQuota, err := GetUserQuota(token.UserId)
	if err != nil {
		return err
	}
	if userQuota < quota {
		return errors.New("用户额度不足")
	}
	quotaTooLow := userQuota >= config.QuotaRemindThreshold && userQuota-quota < config.QuotaRemindThreshold
	noMoreQuota := userQuota-quota <= 0
	if quotaTooLow || noMoreQuota {
		go func() {
			email, err := GetUserEmail(token.UserId)
			if err != nil {
				logger.SysError("failed to fetch user email: " + err.Error())
			}
			prompt := "额度提醒"
			var contentText string
			if noMoreQuota {
				contentText = "您的额度已用尽"
			} else {
				contentText = "您的额度即将用尽"
			}
			if email != "" {
				topUpLink := fmt.Sprintf("%s/topup", config.ServerAddress)
				content := message.EmailTemplate(
					prompt,
					fmt.Sprintf(`
						<p>您好！</p>
						<p>%s，当前剩余额度为 <strong>%d</strong>。</p>
						<p>为了不影响您的使用，请及时充值。</p>
						<p style="text-align: center; margin: 30px 0;">
							<a href="%s" style="background-color: #007bff; color: white; padding: 12px 24px; text-decoration: none; border-radius: 4px; display: inline-block;">立即充值</a>
						</p>
						<p style="color: #666;">如果按钮无法点击，请复制以下链接到浏览器中打开：</p>
						<p style="background-color: #f8f8f8; padding: 10px; border-radius: 4px; word-break: break-all;">%s</p>
					`, contentText, userQuota, topUpLink, topUpLink),
				)
				err = message.SendEmail(prompt, email, content)
				if err != nil {
					logger.SysError("failed to send email: " + err.Error())
				}
			}
		}()
	}
	if !token.UnlimitedQuota {
		err = DecreaseTokenQuota(tokenId, quota)
		if err != nil {
			return err
		}
	}
	err = DecreaseUserQuota(token.UserId, quota)
	return err
}

func PostConsumeTokenQuota(tokenId int, quota int64, model string) (err error) {
	return PostConsumeTokenQuotaWithMapping(tokenId, quota, model, "")
}

func PostConsumeTokenQuotaWithMapping(tokenId int, quota int64, requestModel string, actualModel string) (err error) {
	token, err := GetTokenById(tokenId)
	if err != nil {
		return err
	}
	if quota > 0 {
		err = DecreaseUserQuota(token.UserId, quota)
		_ = token.ConsumeModelQuotaWithMapping(requestModel, actualModel, quota)
	} else {
		err = IncreaseUserQuota(token.UserId, -quota)
	}
	if !token.UnlimitedQuota {
		if quota > 0 {
			err = DecreaseTokenQuota(tokenId, quota)
		} else {
			err = IncreaseTokenQuota(tokenId, -quota)
		}
		if err != nil {
			return err
		}
	}
	return nil
}