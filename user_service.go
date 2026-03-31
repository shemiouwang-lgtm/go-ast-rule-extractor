// user_service.go
package service

import "errors"

// 假设的 repo 接口（仅用于演示，无需真实实现）
type MemberRepo interface {
	GetByPhone(phone string) (*Member, error)
}

type Member struct {
	IsVIP bool
}

type UserService struct {
	memberRepo MemberRepo
}

// NeedCaptcha 判断是否需要图形验证码
// 业务规则：
// - 手机号为空：需要
// - 已注册 VIP 会员：不需要
// - 查询失败：视为新用户，需要
// - 其他：需要
func (s *UserService) NeedCaptcha(phone string) bool {
	if phone == "" {
		return true
	}
	member, err := s.memberRepo.GetByPhone(phone)
	if err != nil {
		return true // 查询失败视为新用户
	}
	if member != nil && member.IsVIP {
		return false
	}
	return true
}