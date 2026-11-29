DO $$
BEGIN
    IF EXISTS (
        SELECT 1
        FROM information_schema.columns
        WHERE table_schema = 'public'
          AND table_name = 'order_items'
          AND column_name = 'proudct_id'
    ) THEN
        ALTER TABLE order_items RENAME COLUMN proudct_id TO product_id;
    END IF;
END $$;
