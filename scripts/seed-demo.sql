-- Reference data only: safe to re-run; no user or password is created.
INSERT INTO categories (id,name,description) VALUES
('550e8400-e29b-41d4-a716-446655440000','Informatique','Matériel et accessoires informatiques'),
('550e8400-e29b-41d4-a716-446655440001','Livres','Livres et documentation')
ON CONFLICT DO NOTHING;
