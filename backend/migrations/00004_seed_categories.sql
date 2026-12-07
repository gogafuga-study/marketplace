-- +goose Up
    INSERT into categories(name)
    VALUES ('Электроника'),('Одежда'),('Дом и сад'),('Спорт'),('Другое');
-- +goose Down
    DELETE FROM categories
    WHERE name IN('Электроника','Одежда','Дом и сад','Спорт','Другое');