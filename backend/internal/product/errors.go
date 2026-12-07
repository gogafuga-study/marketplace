package product

import "errors"

var ErrInvalidInput = errors.New("некорректный ввод")
var ErrCategoryNotFound = errors.New("несуществующая категория")
var ErrProductNotFound = errors.New("несуществующий товар")
var ErrForbidden = errors.New("нельзя изменить чужой товар")
var ErrUnauthorized = errors.New("не авторизован")
var ErrImageNotFound = errors.New("изображение не найдено")
