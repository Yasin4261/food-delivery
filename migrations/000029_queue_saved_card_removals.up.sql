CREATE TABLE saved_card_removals (
    id bigserial PRIMARY KEY,
    card_user_key varchar(255) NOT NULL,
    card_token varchar(255) NOT NULL,
    retry_at timestamptz NOT NULL DEFAULT now(),
    UNIQUE (card_user_key, card_token)
);

WITH cards AS (
    DELETE FROM payment_methods p USING users u
    WHERE p.user_id = u.id AND NOT u.is_active AND u.password_hash = ''
    RETURNING p.card_user_key, p.card_token
)
INSERT INTO saved_card_removals (card_user_key, card_token)
SELECT card_user_key, card_token FROM cards
ON CONFLICT DO NOTHING;
