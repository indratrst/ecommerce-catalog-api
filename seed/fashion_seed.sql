-- Seed data fashion: kategori, produk, dan varian.
-- Idempoten: aman dijalankan berulang tanpa membuat duplikat.
-- Foto memakai Pexels (lisensi bebas pakai) yang dicari per kata kunci produk.
-- Jalankan: docker exec -i go_postgres_db psql -U postgres -d ecommerce_catalog_db < seed/fashion_seed.sql

BEGIN;

-- 1. Kategori fashion
INSERT INTO categories (name, slug, description, image, created_at, updated_at)
VALUES
    ('Pakaian Pria', 'pakaian-pria', 'Koleksi pakaian pria casual hingga formal.', 'https://images.pexels.com/photos/14773602/pexels-photo-14773602.jpeg?auto=compress&cs=tinysrgb&w=800', now(), now()),
    ('Pakaian Wanita', 'pakaian-wanita', 'Koleksi pakaian wanita untuk sehari-hari dan acara.', 'https://images.pexels.com/photos/29277214/pexels-photo-29277214.jpeg?auto=compress&cs=tinysrgb&w=800', now(), now()),
    ('Sepatu', 'sepatu', 'Sepatu sneakers, formal, dan olahraga.', 'https://images.pexels.com/photos/12526086/pexels-photo-12526086.jpeg?auto=compress&cs=tinysrgb&w=800', now(), now()),
    ('Tas', 'tas', 'Tas tote, sling, ransel, dan clutch.', 'https://images.pexels.com/photos/17836626/pexels-photo-17836626.jpeg?auto=compress&cs=tinysrgb&w=800', now(), now()),
    ('Aksesori', 'aksesori', 'Pelengkap gaya seperti topi, kacamata, dan ikat pinggang.', 'https://images.pexels.com/photos/5202048/pexels-photo-5202048.jpeg?auto=compress&cs=tinysrgb&w=800', now(), now()),
    ('Pakaian Olahraga', 'pakaian-olahraga', 'Pakaian dan perlengkapan olahraga yang nyaman.', 'https://images.pexels.com/photos/18932214/pexels-photo-18932214.jpeg?auto=compress&cs=tinysrgb&w=800', now(), now())
ON CONFLICT (slug) DO UPDATE
SET name = EXCLUDED.name,
    description = EXCLUDED.description,
    image = EXCLUDED.image,
    updated_at = now();

-- 2. Produk fashion
INSERT INTO products (category_id, title, price, original_price, description, image, rating_rate, rating_count, created_at, updated_at)
SELECT c.id,
       d.title,
       d.price,
       d.original_price,
       d.description,
       d.image,
       round((3.5 + random() * 1.5)::numeric, 1),
       (10 + floor(random() * 490))::bigint,
       now(),
       now()
FROM (VALUES
    -- Pakaian Pria
    ('pakaian-pria', 'Kemeja Flanel Pria Lengan Panjang', 189000, 249000,
     'Kemeja flanel bahan katun tebal dengan motif kotak klasik, nyaman dipakai harian maupun hangout.', 'https://images.pexels.com/photos/14773602/pexels-photo-14773602.jpeg?auto=compress&cs=tinysrgb&w=800'),
    ('pakaian-pria', 'Kaos Polos Premium Cotton Combed', 89000, 119000,
     'Kaos polos berbahan cotton combed 30s yang adem, jahitan rapi, cocok untuk gaya kasual.', 'https://images.pexels.com/photos/8532616/pexels-photo-8532616.jpeg?auto=compress&cs=tinysrgb&w=800'),
    ('pakaian-pria', 'Celana Chino Slim Fit', 229000, 299000,
     'Celana chino potongan slim fit dengan bahan stretch yang fleksibel untuk aktivitas sehari-hari.', 'https://images.pexels.com/photos/29547631/pexels-photo-29547631.jpeg?auto=compress&cs=tinysrgb&w=800'),

    -- Pakaian Wanita
    ('pakaian-wanita', 'Dress Midi Floral', 259000, 329000,
     'Dress midi dengan motif floral lembut, bahan viscose yang jatuh dan nyaman dipakai seharian.', 'https://images.pexels.com/photos/29277214/pexels-photo-29277214.jpeg?auto=compress&cs=tinysrgb&w=800'),
    ('pakaian-wanita', 'Blouse Katun Lengan Puff', 179000, 219000,
     'Blouse katun dengan detail lengan puff yang feminin, pas untuk acara santai maupun kerja.', 'https://images.pexels.com/photos/18742643/pexels-photo-18742643.jpeg?auto=compress&cs=tinysrgb&w=800'),
    ('pakaian-wanita', 'Rok Plisket High Waist', 159000, 199000,
     'Rok plisket high waist dengan bahan ceruty yang ringan dan jatuh, memberi kesan elegan.', 'https://images.pexels.com/photos/4271569/pexels-photo-4271569.jpeg?auto=compress&cs=tinysrgb&w=800'),

    -- Sepatu
    ('sepatu', 'Sneakers Canvas Classic', 349000, 429000,
     'Sneakers canvas klasik dengan sol karet anti slip, cocok untuk gaya kasual sehari-hari.', 'https://images.pexels.com/photos/12526086/pexels-photo-12526086.jpeg?auto=compress&cs=tinysrgb&w=800'),
    ('sepatu', 'Sepatu Formal Kulit Pria', 499000, 649000,
     'Sepatu formal berbahan kulit sintetis premium dengan sol empuk untuk kenyamanan kerja.', 'https://images.pexels.com/photos/15557052/pexels-photo-15557052.jpeg?auto=compress&cs=tinysrgb&w=800'),
    ('sepatu', 'Running Shoes Lightweight', 599000, 799000,
     'Sepatu lari ringan dengan bantalan responsif dan upper breathable untuk performa maksimal.', 'https://images.pexels.com/photos/260044/pexels-photo-260044.jpeg?auto=compress&cs=tinysrgb&w=800'),

    -- Tas
    ('tas', 'Tote Bag Kanvas', 149000, 189000,
     'Tote bag kanvas tebal dengan ruang luas, dilengkapi kantong dalam untuk barang kecil.', 'https://images.pexels.com/photos/17836626/pexels-photo-17836626.jpeg?auto=compress&cs=tinysrgb&w=800'),
    ('tas', 'Sling Bag Kulit Sintetis', 199000, 259000,
     'Sling bag kulit sintetis dengan tali adjustable, ringkas dan stylish untuk aktivitas harian.', 'https://images.pexels.com/photos/9800706/pexels-photo-9800706.jpeg?auto=compress&cs=tinysrgb&w=800'),
    ('tas', 'Backpack Daypack Anti Air', 329000, 399000,
     'Ransel daypack dengan bahan anti air, kompartemen laptop, dan punggung berbusa empuk.', 'https://images.pexels.com/photos/9629915/pexels-photo-9629915.jpeg?auto=compress&cs=tinysrgb&w=800'),

    -- Aksesori
    ('aksesori', 'Topi Baseball', 79000, 99000,
     'Topi baseball dengan bahan twill dan strap adjustable, melengkapi gaya kasual kamu.', 'https://images.pexels.com/photos/27401299/pexels-photo-27401299.jpeg?auto=compress&cs=tinysrgb&w=800'),
    ('aksesori', 'Kacamata Hitam UV400', 139000, 179000,
     'Kacamata hitam dengan lensa UV400 melindungi mata dari sinar matahari, frame ringan.', 'https://images.pexels.com/photos/5202048/pexels-photo-5202048.jpeg?auto=compress&cs=tinysrgb&w=800'),
    ('aksesori', 'Ikat Pinggang Kulit', 129000, 159000,
     'Ikat pinggang kulit dengan buckle metal, cocok untuk celana formal maupun kasual.', 'https://images.pexels.com/photos/31959216/pexels-photo-31959216.jpeg?auto=compress&cs=tinysrgb&w=800'),

    -- Pakaian Olahraga
    ('pakaian-olahraga', 'Legging Sport Wanita', 149000, 189000,
     'Legging sport bahan stretch dengan pinggang tinggi, nyaman untuk yoga dan latihan.', 'https://images.pexels.com/photos/18932214/pexels-photo-18932214.jpeg?auto=compress&cs=tinysrgb&w=800'),
    ('pakaian-olahraga', 'Jersey Running Dry-Fit', 169000, 209000,
     'Jersey lari bahan dry-fit yang cepat kering dan breathable untuk aktivitas intens.', 'https://images.pexels.com/photos/8084772/pexels-photo-8084772.jpeg?auto=compress&cs=tinysrgb&w=800'),
    ('pakaian-olahraga', 'Sports Bra Seamless', 119000, 149000,
     'Sports bra seamless dengan dukungan nyaman dan bahan lembut untuk latihan ringan hingga sedang.', 'https://images.pexels.com/photos/8483369/pexels-photo-8483369.jpeg?auto=compress&cs=tinysrgb&w=800')
) AS d(category_slug, title, price, original_price, description, image)
JOIN categories c ON c.slug = d.category_slug
WHERE NOT EXISTS (
    SELECT 1 FROM products p WHERE p.title = d.title
);

-- 2b. Sinkronkan foto produk yang sudah ada (agar seed ulang ikut memperbarui gambar)
UPDATE products p
SET image = d.image, updated_at = now()
FROM (VALUES
    ('Kemeja Flanel Pria Lengan Panjang', 'https://images.pexels.com/photos/14773602/pexels-photo-14773602.jpeg?auto=compress&cs=tinysrgb&w=800'),
    ('Kaos Polos Premium Cotton Combed', 'https://images.pexels.com/photos/8532616/pexels-photo-8532616.jpeg?auto=compress&cs=tinysrgb&w=800'),
    ('Celana Chino Slim Fit', 'https://images.pexels.com/photos/29547631/pexels-photo-29547631.jpeg?auto=compress&cs=tinysrgb&w=800'),
    ('Dress Midi Floral', 'https://images.pexels.com/photos/29277214/pexels-photo-29277214.jpeg?auto=compress&cs=tinysrgb&w=800'),
    ('Blouse Katun Lengan Puff', 'https://images.pexels.com/photos/18742643/pexels-photo-18742643.jpeg?auto=compress&cs=tinysrgb&w=800'),
    ('Rok Plisket High Waist', 'https://images.pexels.com/photos/4271569/pexels-photo-4271569.jpeg?auto=compress&cs=tinysrgb&w=800'),
    ('Sneakers Canvas Classic', 'https://images.pexels.com/photos/12526086/pexels-photo-12526086.jpeg?auto=compress&cs=tinysrgb&w=800'),
    ('Sepatu Formal Kulit Pria', 'https://images.pexels.com/photos/15557052/pexels-photo-15557052.jpeg?auto=compress&cs=tinysrgb&w=800'),
    ('Running Shoes Lightweight', 'https://images.pexels.com/photos/260044/pexels-photo-260044.jpeg?auto=compress&cs=tinysrgb&w=800'),
    ('Tote Bag Kanvas', 'https://images.pexels.com/photos/17836626/pexels-photo-17836626.jpeg?auto=compress&cs=tinysrgb&w=800'),
    ('Sling Bag Kulit Sintetis', 'https://images.pexels.com/photos/9800706/pexels-photo-9800706.jpeg?auto=compress&cs=tinysrgb&w=800'),
    ('Backpack Daypack Anti Air', 'https://images.pexels.com/photos/9629915/pexels-photo-9629915.jpeg?auto=compress&cs=tinysrgb&w=800'),
    ('Topi Baseball', 'https://images.pexels.com/photos/27401299/pexels-photo-27401299.jpeg?auto=compress&cs=tinysrgb&w=800'),
    ('Kacamata Hitam UV400', 'https://images.pexels.com/photos/5202048/pexels-photo-5202048.jpeg?auto=compress&cs=tinysrgb&w=800'),
    ('Ikat Pinggang Kulit', 'https://images.pexels.com/photos/31959216/pexels-photo-31959216.jpeg?auto=compress&cs=tinysrgb&w=800'),
    ('Legging Sport Wanita', 'https://images.pexels.com/photos/18932214/pexels-photo-18932214.jpeg?auto=compress&cs=tinysrgb&w=800'),
    ('Jersey Running Dry-Fit', 'https://images.pexels.com/photos/8084772/pexels-photo-8084772.jpeg?auto=compress&cs=tinysrgb&w=800'),
    ('Sports Bra Seamless', 'https://images.pexels.com/photos/8483369/pexels-photo-8483369.jpeg?auto=compress&cs=tinysrgb&w=800')
) AS d(title, image)
WHERE p.title = d.title;

-- 3. Varian produk
INSERT INTO product_variants (product_id, size, color, stock, is_active, created_at, updated_at)
SELECT p.id,
       d.size,
       d.color,
       d.stock,
       true,
       now(),
       now()
FROM (VALUES
    -- Kemeja Flanel
    ('Kemeja Flanel Pria Lengan Panjang', 'S', 'Merah', 20),
    ('Kemeja Flanel Pria Lengan Panjang', 'M', 'Merah', 30),
    ('Kemeja Flanel Pria Lengan Panjang', 'L', 'Biru', 25),
    ('Kemeja Flanel Pria Lengan Panjang', 'XL', 'Biru', 15),

    -- Kaos Polos
    ('Kaos Polos Premium Cotton Combed', 'S', 'Hitam', 40),
    ('Kaos Polos Premium Cotton Combed', 'M', 'Hitam', 50),
    ('Kaos Polos Premium Cotton Combed', 'L', 'Putih', 45),
    ('Kaos Polos Premium Cotton Combed', 'XL', 'Putih', 30),

    -- Celana Chino
    ('Celana Chino Slim Fit', '30', 'Khaki', 18),
    ('Celana Chino Slim Fit', '32', 'Khaki', 22),
    ('Celana Chino Slim Fit', '34', 'Navy', 16),

    -- Dress Midi
    ('Dress Midi Floral', 'S', 'Pink', 14),
    ('Dress Midi Floral', 'M', 'Pink', 20),
    ('Dress Midi Floral', 'L', 'Pink', 12),

    -- Blouse Puff
    ('Blouse Katun Lengan Puff', 'S', 'Putih', 16),
    ('Blouse Katun Lengan Puff', 'M', 'Putih', 24),
    ('Blouse Katun Lengan Puff', 'L', 'Krem', 18),

    -- Rok Plisket
    ('Rok Plisket High Waist', 'S', 'Coklat', 20),
    ('Rok Plisket High Waist', 'M', 'Coklat', 26),
    ('Rok Plisket High Waist', 'L', 'Hitam', 14),

    -- Sneakers Canvas
    ('Sneakers Canvas Classic', '39', 'Putih', 12),
    ('Sneakers Canvas Classic', '40', 'Putih', 20),
    ('Sneakers Canvas Classic', '41', 'Hitam', 18),
    ('Sneakers Canvas Classic', '42', 'Hitam', 15),

    -- Sepatu Formal
    ('Sepatu Formal Kulit Pria', '40', 'Hitam', 10),
    ('Sepatu Formal Kulit Pria', '41', 'Hitam', 14),
    ('Sepatu Formal Kulit Pria', '42', 'Coklat', 12),

    -- Running Shoes
    ('Running Shoes Lightweight', '40', 'Abu-abu', 15),
    ('Running Shoes Lightweight', '41', 'Abu-abu', 18),
    ('Running Shoes Lightweight', '42', 'Biru', 16),
    ('Running Shoes Lightweight', '43', 'Biru', 11),

    -- Tote Bag
    ('Tote Bag Kanvas', 'All Size', 'Natural', 35),
    ('Tote Bag Kanvas', 'All Size', 'Hitam', 28),

    -- Sling Bag
    ('Sling Bag Kulit Sintetis', 'All Size', 'Coklat', 22),
    ('Sling Bag Kulit Sintetis', 'All Size', 'Hitam', 26),

    -- Backpack
    ('Backpack Daypack Anti Air', 'All Size', 'Hitam', 20),
    ('Backpack Daypack Anti Air', 'All Size', 'Navy', 17),

    -- Topi Baseball
    ('Topi Baseball', 'All Size', 'Hitam', 40),
    ('Topi Baseball', 'All Size', 'Putih', 32),

    -- Kacamata Hitam
    ('Kacamata Hitam UV400', 'All Size', 'Hitam', 30),
    ('Kacamata Hitam UV400', 'All Size', 'Coklat', 22),

    -- Ikat Pinggang
    ('Ikat Pinggang Kulit', 'M', 'Hitam', 25),
    ('Ikat Pinggang Kulit', 'L', 'Coklat', 18),

    -- Legging Sport
    ('Legging Sport Wanita', 'S', 'Hitam', 24),
    ('Legging Sport Wanita', 'M', 'Hitam', 30),
    ('Legging Sport Wanita', 'L', 'Navy', 20),

    -- Jersey Running
    ('Jersey Running Dry-Fit', 'M', 'Biru', 22),
    ('Jersey Running Dry-Fit', 'L', 'Biru', 26),
    ('Jersey Running Dry-Fit', 'XL', 'Merah', 15),

    -- Sports Bra
    ('Sports Bra Seamless', 'S', 'Pink', 18),
    ('Sports Bra Seamless', 'M', 'Pink', 24),
    ('Sports Bra Seamless', 'L', 'Hitam', 16)
) AS d(title, size, color, stock)
JOIN products p ON p.title = d.title
WHERE NOT EXISTS (
    SELECT 1 FROM product_variants v
    WHERE v.product_id = p.id
      AND v.size = d.size
      AND v.color IS NOT DISTINCT FROM d.color
);

COMMIT;
