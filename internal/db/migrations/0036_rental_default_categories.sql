-- Rental-schedule default categories: every org gets one expense category
-- per Item 21 label the original 15 defaults left uncovered. Orgs created
-- from now on get them from core.SeedDefaultCategories; this backfills
-- existing orgs. A category an org already has under the same name is left
-- untouched (ON CONFLICT DO NOTHING), so nothing an owner set up changes.
INSERT INTO categories (org_id, name, type, default_gst_code, capital, item21_label)
SELECT o.id, v.name, 'expense', v.gst, false, v.label
FROM orgs o
CROSS JOIN (VALUES
    ('Land tax',                    'N-T', 'land_tax'),
    ('Cleaning',                    'GST', 'cleaning'),
    ('Gardening & lawn mowing',     'GST', 'gardening'),
    ('Pest control',                'GST', 'pest_control'),
    ('Stationery, phone & postage', 'GST', 'stationery'),
    ('Borrowing costs',             'INP', 'borrowing'),
    ('Advertising for tenants',     'GST', 'advertising')
) AS v(name, gst, label)
ON CONFLICT (org_id, name) DO NOTHING;
