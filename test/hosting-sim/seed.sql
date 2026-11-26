-- WordPress-like test database with the tricky cases a dump must survive.
CREATE DATABASE wpdb CHARACTER SET utf8mb4 COLLATE utf8mb4_unicode_ci;
CREATE USER 'wpuser'@'localhost' IDENTIFIED BY 'wppass';
CREATE USER 'wpuser'@'%' IDENTIFIED BY 'wppass';
GRANT ALL PRIVILEGES ON wpdb.* TO 'wpuser'@'localhost';
GRANT ALL PRIVILEGES ON wpdb.* TO 'wpuser'@'%';
CREATE DATABASE shopdb CHARACTER SET utf8mb4;
GRANT ALL PRIVILEGES ON shopdb.* TO 'wpuser'@'localhost';
GRANT ALL PRIVILEGES ON shopdb.* TO 'wpuser'@'%';
FLUSH PRIVILEGES;

USE wpdb;
CREATE TABLE wp_posts (
  ID bigint unsigned NOT NULL AUTO_INCREMENT,
  post_title text NOT NULL,
  post_content longtext NOT NULL,
  post_date datetime NOT NULL DEFAULT '2000-01-01 00:00:00',
  modified timestamp NOT NULL DEFAULT CURRENT_TIMESTAMP,
  price decimal(10,2) DEFAULT NULL,
  ratio double DEFAULT NULL,
  flags bit(4) DEFAULT b'0101',
  thumb blob,
  meta json DEFAULT NULL,
  title_len int GENERATED ALWAYS AS (char_length(post_title)) VIRTUAL,
  PRIMARY KEY (ID)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;

INSERT INTO wp_posts (post_title, post_content, post_date, price, ratio, thumb, meta) VALUES
('Merhaba dünya 👋', 'İçerik: tırnak '' çift " ters \\ yeni\nsatır\rCR tab\tson', '2026-11-19 10:00:00', 12.50, 0.333333333333, 0x00FF10, '{"a":1,"b":"ç"}'),
('NULL alanlar', '', '2026-11-18 09:30:00', NULL, NULL, NULL, NULL),
('Ctrl-Z \Z ve NUL', CONCAT('a', CHAR(0), 'b', CHAR(26), 'c'), '2026-01-01 00:00:00', -0.01, 1e300, '', '[]');

-- 20 000 more rows so the dump spans several INSERT statements
INSERT INTO wp_posts (post_title, post_content, price, thumb)
SELECT CONCAT('Yazı ', seq), REPEAT(CONCAT('lorem ipsum ', seq, ' şğüöçı '), 20), seq / 7, UNHEX(SHA2(seq, 256))
FROM seq_1_to_20000;

CREATE TABLE wp_options (option_id int PRIMARY KEY, option_name varchar(191) UNIQUE, option_value longtext) ENGINE=InnoDB;
INSERT INTO wp_options VALUES (1, 'siteurl', 'http://127.0.0.1:8088'), (2, 'blogname', 'Test Sitesi');

CREATE TABLE wp_log (id int AUTO_INCREMENT PRIMARY KEY, msg varchar(100)) ENGINE=MyISAM;
INSERT INTO wp_log (msg) VALUES ('myisam satırı');

CREATE VIEW v_recent AS SELECT ID, post_title FROM wp_posts WHERE ID < 10;

DELIMITER ;;
CREATE TRIGGER trg_log AFTER INSERT ON wp_options FOR EACH ROW BEGIN INSERT INTO wp_log (msg) VALUES (CONCAT('yeni: ', NEW.option_name)); END;;
CREATE PROCEDURE post_count(OUT n int) BEGIN SELECT COUNT(*) INTO n FROM wp_posts; END;;
DELIMITER ;

USE shopdb;
CREATE TABLE orders (id int PRIMARY KEY, total decimal(12,2), note varchar(50)) ENGINE=InnoDB;
INSERT INTO orders VALUES (1, 99.90, 'ilk sipariş'), (2, 0.00, NULL);
