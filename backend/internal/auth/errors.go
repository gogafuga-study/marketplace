package auth

import "errors"

var ErrEmailAlreadyExists = errors.New("email уже зарегистрирован")
var ErrInvalidInput = errors.New("некорректный ввод")
var ErrInvalidLogin = errors.New("неверный email или пароль")
var ErrInvalidRefreshToken = errors.New("недействительный токен")
