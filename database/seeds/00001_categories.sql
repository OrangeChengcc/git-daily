INSERT INTO categories (name, position) VALUES
    ('AI', 1), ('开发工具', 2), ('设计', 3), ('效率', 4)
ON CONFLICT (name) DO NOTHING;
