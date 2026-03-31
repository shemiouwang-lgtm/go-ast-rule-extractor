// service.go
package main

type Repo struct{}

func (r *Repo) GetUser(id int) (*User, error) { return nil, nil }

type User struct{ VIP bool }

var repo = &Repo{}

func CheckAccess(userID int, roles []string) bool {
	if userID <= 0 {
		return false
	}
	user, _ := repo.GetUser(userID)
	if user != nil && user.VIP {
		return true
	}
	if len(roles) > 0 && roles[0] == "admin" {
		return true
	}
	return false
}
