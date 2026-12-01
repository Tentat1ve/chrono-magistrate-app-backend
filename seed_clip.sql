UPDATE dignitarie_lists AS d SET clip_description = captions.caption
FROM (VALUES
    ('Ибрагим-паша Паргалы', 'A color painted portrait of a man in a red fez and a golden embroidered military uniform.'),
    ('Мехмед-паша Соколлу', 'An Ottoman miniature of a turbaned rider on a black horse wearing a dark striped robe.'),
    ('Марк Ульпий Траян', 'A white marble bust of a clean-shaven Roman emperor with short hair and a stone cuirass.'),
    ('Марк Аврелий', 'A pale stone bust of a bearded Roman emperor with thick curly hair on a black pedestal.'),
    ('Михаил Борисович Шеин', 'A medieval miniature of several people in red and green robes inside a wooden room.'),
    ('Кара-Мустафа-паша', 'A monochrome engraving of a turbaned man inside an ornate circular portrait frame.'),
    ('Рустем-паша', 'An Ottoman miniature of a man in a white turban and orange robes seated among flowers.'),
    ('Публий Элий Адриан', 'A stone head of a Roman emperor with short curls against a dark background.')
) AS captions(name, caption)
WHERE d.name = captions.name AND d.clip_description = '';
