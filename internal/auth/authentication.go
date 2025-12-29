package auth

import (
	"github.com/alexedwards/argon2id"
)

func HashPassword(password string)(string, error) {
	//Hash the given password using argon2id.CreateHash function
	argon2id.CreateHash(...)
}

func CheckPasswordHash(password, hash string)(bool, error){
	//Use argon2id.ComparePasswordAndHash function to compare pass entered in the http request with pass stored in db
}