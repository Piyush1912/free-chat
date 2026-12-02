-- Drift: the whole database.
-- For a new, empty database only. `make db-reset` drops and makes the
-- databases again, then loads this file.
--
-- Notes
--   * Guests come for one visit. Only member names must be unique.
--   * Messages and letters get time-ordered ids from the app (internal/id).
--     So the server can send a message before its row is saved, and old
--     rows are deleted by id range.
--   * Every time is UTC. The connection sets time_zone = '+00:00'.

SET NAMES utf8mb4;

CREATE TABLE users (
    id             BIGINT UNSIGNED NOT NULL AUTO_INCREMENT PRIMARY KEY,
    kind           ENUM('guest', 'member') NOT NULL,
    role           ENUM('user', 'moderator', 'admin') NOT NULL DEFAULT 'user',
    name           VARCHAR(32) NOT NULL,
    gender         ENUM('male', 'female', 'non-binary', 'femboy', 'other', 'couple') NOT NULL,
    age            TINYINT UNSIGNED NOT NULL,
    -- Free-form "here to" tags.
    tags           JSON NOT NULL DEFAULT (JSON_ARRAY()),
    about          VARCHAR(140) NOT NULL DEFAULT '',
    -- Card settings: who may knock, and whether strangers see the gender.
    knocks_from    ENUM('anyone', 'members', 'nobody') NOT NULL DEFAULT 'anyone',
    hide_gender    BOOLEAN NOT NULL DEFAULT FALSE,
    -- Typed by the user ("Mumbai"). Optional.
    location       VARCHAR(40) NOT NULL DEFAULT '',
    -- Two-letter country code from GeoIP at sign-up. NULL when unknown.
    country_code   CHAR(2) NULL,
    photo_media_id BIGINT UNSIGNED NULL,
    email          VARCHAR(255) NULL,
    password_hash  VARCHAR(255) NULL,
    -- Member names are unique. Guest names are not (NULLs never clash).
    member_name    VARCHAR(32) AS (CASE WHEN kind = 'member' THEN name END) STORED,
    -- Raised to cancel every token the user holds (ban, role change).
    token_version  INT UNSIGNED NOT NULL DEFAULT 0,
    banned_until   DATETIME NULL,
    muted_until    DATETIME NULL,
    -- HMAC of the client IP. Used only for IP bans. The raw IP is never stored.
    ip_hash        BINARY(32) NULL,
    -- The terms version the user agreed to, and when. A later change to the
    -- terms can ask again.
    terms_version     VARCHAR(16) NULL,
    terms_accepted_at DATETIME NULL,
    last_seen_at   DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
    created_at     DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,

    UNIQUE KEY uniq_email (email),
    UNIQUE KEY uniq_member_name (member_name),
    KEY idx_guest_sweep (kind, last_seen_at),
    -- Claiming a guest name looks up older guests with that name.
    KEY idx_guest_name (kind, name),
    CONSTRAINT chk_age CHECK (age BETWEEN 18 AND 99),
    CONSTRAINT chk_member_credentials CHECK (kind = 'guest' OR (email IS NOT NULL AND password_hash IS NOT NULL))
) ENGINE = InnoDB DEFAULT CHARSET = utf8mb4 COLLATE = utf8mb4_0900_ai_ci;

-- A room is made with is_live = FALSE and turned on when ready.
CREATE TABLE rooms (
    id         INT UNSIGNED NOT NULL AUTO_INCREMENT PRIMARY KEY,
    slug       VARCHAR(32) NOT NULL,
    name       VARCHAR(64) NOT NULL,
    is_live    BOOLEAN NOT NULL DEFAULT FALSE,
    created_by BIGINT UNSIGNED NULL,
    created_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,

    UNIQUE KEY uniq_slug (slug),
    CONSTRAINT fk_rooms_creator FOREIGN KEY (created_by) REFERENCES users (id) ON DELETE SET NULL
) ENGINE = InnoDB DEFAULT CHARSET = utf8mb4 COLLATE = utf8mb4_0900_ai_ci;

INSERT INTO rooms (id, slug, name, is_live) VALUES (1, 'main', 'Main Room', TRUE);

-- Images only. Files are on disk as <variant>/<file_key>.jpg.
CREATE TABLE media (
    id         BIGINT UNSIGNED NOT NULL AUTO_INCREMENT PRIMARY KEY,
    owner_id   BIGINT UNSIGNED NOT NULL,
    -- A blurred image is its own row and points at the original. The sender
    -- and moderators can still open the original; everyone else gets only
    -- the blurred copy (docs/private-images.md).
    source_id  BIGINT UNSIGNED NULL,
    file_key   CHAR(26) NOT NULL,
    sha256     BINARY(32) NOT NULL,
    width      SMALLINT UNSIGNED NOT NULL,
    height     SMALLINT UNSIGNED NOT NULL,
    bytes      INT UNSIGNED NOT NULL,
    removed_at DATETIME NULL,
    created_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,

    UNIQUE KEY uniq_file_key (file_key),
    KEY idx_sha256 (sha256),
    KEY idx_source (source_id),
    CONSTRAINT fk_media_owner FOREIGN KEY (owner_id) REFERENCES users (id) ON DELETE CASCADE,
    CONSTRAINT fk_media_source FOREIGN KEY (source_id) REFERENCES media (id) ON DELETE CASCADE
) ENGINE = InnoDB;

ALTER TABLE users
    ADD CONSTRAINT fk_users_photo FOREIGN KEY (photo_media_id) REFERENCES media (id) ON DELETE SET NULL;

-- A removed image can never be uploaded again, by anyone.
CREATE TABLE banned_media_hashes (
    sha256     BINARY(32) NOT NULL PRIMARY KEY,
    created_by BIGINT UNSIGNED NULL,
    created_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,

    CONSTRAINT fk_banned_hash_creator FOREIGN KEY (created_by) REFERENCES users (id) ON DELETE SET NULL
) ENGINE = InnoDB;

-- Exactly one of room_id and recipient_id is set. The app checks this,
-- because MySQL does not allow CHECK on columns with foreign key actions.
CREATE TABLE messages (
    id           BIGINT UNSIGNED NOT NULL PRIMARY KEY,
    room_id      INT UNSIGNED NULL,
    recipient_id BIGINT UNSIGNED NULL,
    sender_id    BIGINT UNSIGNED NOT NULL,
    sender_name  VARCHAR(32) NOT NULL,
    body         VARCHAR(1000) NOT NULL DEFAULT '',
    media_id     BIGINT UNSIGNED NULL,
    -- The image opens one time for each viewer.
    view_once    BOOLEAN NOT NULL DEFAULT FALSE,
    hidden_at    DATETIME NULL,

    KEY idx_room (room_id, id),
    KEY idx_sender (sender_id, id),
    CONSTRAINT fk_messages_room FOREIGN KEY (room_id) REFERENCES rooms (id) ON DELETE CASCADE,
    CONSTRAINT fk_messages_recipient FOREIGN KEY (recipient_id) REFERENCES users (id) ON DELETE CASCADE,
    CONSTRAINT fk_messages_sender FOREIGN KEY (sender_id) REFERENCES users (id) ON DELETE CASCADE,
    CONSTRAINT fk_messages_media FOREIGN KEY (media_id) REFERENCES media (id) ON DELETE SET NULL
) ENGINE = InnoDB DEFAULT CHARSET = utf8mb4 COLLATE = utf8mb4_0900_ai_ci;

-- One row for each (message, viewer) that opened a view-once image. There
-- is no foreign key to messages: messages are saved in the background, and
-- someone can open the image before its row is saved.
CREATE TABLE message_views (
    message_id BIGINT UNSIGNED NOT NULL,
    viewer_id  BIGINT UNSIGNED NOT NULL,
    viewed_at  DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,

    PRIMARY KEY (message_id, viewer_id)
) ENGINE = InnoDB;

-- Letters are slow mail between members who have talked. They are written
-- in an open chat and arrive hours later.
CREATE TABLE letters (
    id           BIGINT UNSIGNED NOT NULL PRIMARY KEY,
    sender_id    BIGINT UNSIGNED NOT NULL,
    recipient_id BIGINT UNSIGNED NOT NULL,
    sender_name  VARCHAR(32) NOT NULL,
    body         VARCHAR(1000) NOT NULL,
    deliver_at   DATETIME NOT NULL,
    delivered_at DATETIME NULL,

    KEY idx_due (delivered_at, deliver_at),
    KEY idx_pending (sender_id, recipient_id, delivered_at),
    CONSTRAINT fk_letters_sender FOREIGN KEY (sender_id) REFERENCES users (id) ON DELETE CASCADE,
    CONSTRAINT fk_letters_recipient FOREIGN KEY (recipient_id) REFERENCES users (id) ON DELETE CASCADE
) ENGINE = InnoDB DEFAULT CHARSET = utf8mb4 COLLATE = utf8mb4_0900_ai_ci;

CREATE TABLE blocks (
    blocker_id BIGINT UNSIGNED NOT NULL,
    blocked_id BIGINT UNSIGNED NOT NULL,
    created_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,

    PRIMARY KEY (blocker_id, blocked_id),
    KEY idx_blocked (blocked_id),
    CONSTRAINT fk_blocks_blocker FOREIGN KEY (blocker_id) REFERENCES users (id) ON DELETE CASCADE,
    CONSTRAINT fk_blocks_blocked FOREIGN KEY (blocked_id) REFERENCES users (id) ON DELETE CASCADE
) ENGINE = InnoDB;

-- evidence is a copy taken when the report is made, so it stays after the
-- reported content is deleted.
CREATE TABLE reports (
    id             BIGINT UNSIGNED NOT NULL AUTO_INCREMENT PRIMARY KEY,
    reporter_id    BIGINT UNSIGNED NULL,
    target_type    ENUM('message', 'media', 'user') NOT NULL,
    target_id      BIGINT UNSIGNED NOT NULL,
    target_user_id BIGINT UNSIGNED NULL,
    reason         ENUM('spam', 'harassment', 'nudity', 'violence', 'hate', 'underage', 'scam', 'other') NOT NULL,
    note           VARCHAR(500) NOT NULL DEFAULT '',
    evidence       JSON NOT NULL,
    status         ENUM('open', 'actioned', 'dismissed') NOT NULL DEFAULT 'open',
    handled_by     BIGINT UNSIGNED NULL,
    handled_at     DATETIME NULL,
    created_at     DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,

    UNIQUE KEY uniq_reporter_target (reporter_id, target_type, target_id),
    KEY idx_queue (status, id),
    KEY idx_target (target_type, target_id, status),
    CONSTRAINT fk_reports_reporter FOREIGN KEY (reporter_id) REFERENCES users (id) ON DELETE SET NULL,
    CONSTRAINT fk_reports_target_user FOREIGN KEY (target_user_id) REFERENCES users (id) ON DELETE SET NULL,
    CONSTRAINT fk_reports_handler FOREIGN KEY (handled_by) REFERENCES users (id) ON DELETE SET NULL
) ENGINE = InnoDB DEFAULT CHARSET = utf8mb4 COLLATE = utf8mb4_0900_ai_ci;

-- A log of every moderation action. Rows are only added, never changed.
-- view_media: staff opened someone else's image. The room actions keep the
-- room id in target_id.
CREATE TABLE mod_actions (
    id             BIGINT UNSIGNED NOT NULL AUTO_INCREMENT PRIMARY KEY,
    actor_id       BIGINT UNSIGNED NULL,
    action         ENUM('remove_message', 'remove_media', 'kick', 'mute', 'ban', 'unban', 'set_role',
                        'add_word', 'remove_word', 'dismiss_report', 'auto_hide', 'view_media', 'unmute',
                        'open_room', 'rename_room', 'close_room') NOT NULL,
    target_user_id BIGINT UNSIGNED NULL,
    target_name    VARCHAR(32) NOT NULL DEFAULT '',
    target_id      BIGINT UNSIGNED NULL,
    detail         VARCHAR(500) NOT NULL DEFAULT '',
    created_at     DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,

    KEY idx_target_user (target_user_id),
    CONSTRAINT fk_mod_actions_actor FOREIGN KEY (actor_id) REFERENCES users (id) ON DELETE SET NULL,
    CONSTRAINT fk_mod_actions_target FOREIGN KEY (target_user_id) REFERENCES users (id) ON DELETE SET NULL
) ENGINE = InnoDB DEFAULT CHARSET = utf8mb4 COLLATE = utf8mb4_0900_ai_ci;

-- The live word filter. A phrase (several words) can only block.
CREATE TABLE banned_words (
    id         INT UNSIGNED NOT NULL AUTO_INCREMENT PRIMARY KEY,
    word       VARCHAR(64) NOT NULL,
    action     ENUM('mask', 'block') NOT NULL,
    created_by BIGINT UNSIGNED NULL,
    created_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,

    UNIQUE KEY uniq_word (word),
    CONSTRAINT fk_banned_words_creator FOREIGN KEY (created_by) REFERENCES users (id) ON DELETE SET NULL
) ENGINE = InnoDB DEFAULT CHARSET = utf8mb4 COLLATE = utf8mb4_0900_ai_ci;

-- Short on purpose: Indian mobile networks put many people behind one IP
-- (CGNAT), so an IP ban always ends.
CREATE TABLE ip_bans (
    ip_hash    BINARY(32) NOT NULL PRIMARY KEY,
    expires_at DATETIME NOT NULL,
    reason     VARCHAR(200) NOT NULL DEFAULT '',
    created_by BIGINT UNSIGNED NULL,
    created_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,

    KEY idx_expires (expires_at),
    CONSTRAINT fk_ip_bans_creator FOREIGN KEY (created_by) REFERENCES users (id) ON DELETE SET NULL
) ENGINE = InnoDB;
