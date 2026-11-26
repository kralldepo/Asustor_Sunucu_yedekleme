<?php
/*
 * Remote Runner - temporary backup helper.
 * Uploaded by the NAS for one backup and deleted right after it. It lists the
 * site's files and streams them in batches (fast mode), and streams a
 * gzip-compressed SQL dump of a database — all over HTTPS, no file is written
 * on the hosting. Requests need the secret token; the file stops working
 * after its expiry time and deletes itself when called afterwards.
 */
@ini_set('display_errors', '0');
@ini_set('zlib.output_compression', '0');
@set_time_limit(0);
@ignore_user_abort(false);
if (function_exists('mysqli_report')) {
    mysqli_report(MYSQLI_REPORT_OFF);
}

$RR_TOKEN_SHA256 = '__RR_TOKEN_SHA256__';
$RR_EXPIRES = __RR_EXPIRES__;

function rr_json($code, $data)
{
    if (!headers_sent()) {
        http_response_code($code);
        header('Content-Type: application/json; charset=utf-8');
        header('Cache-Control: no-store');
    }
    $data['rr'] = 1;
    echo json_encode($data);
    exit;
}

if (time() > $RR_EXPIRES) {
    @unlink(__FILE__);
    rr_json(410, array('error' => 'Yardımcının süresi doldu'));
}
if (!isset($_SERVER['REQUEST_METHOD']) || $_SERVER['REQUEST_METHOD'] !== 'POST' || !isset($_POST['token'])
    || !hash_equals($RR_TOKEN_SHA256, hash('sha256', (string)$_POST['token']))) {
    rr_json(403, array('error' => 'forbidden'));
}

$action = isset($_POST['action']) ? (string)$_POST['action'] : '';
if ($action === 'ping') {
    rr_json(200, array('php' => PHP_VERSION, 'mysqli' => extension_loaded('mysqli'), 'gzip' => function_exists('deflate_init'),
        'maxTime' => (int)ini_get('max_execution_time'), 'server' => isset($_SERVER['SERVER_SOFTWARE']) ? $_SERVER['SERVER_SOFTWARE'] : '',
        'files' => 1));
}

/* ---- files (fast mode) ---- */

/* The FTP login folder on this server's disk: the helper sits in the web
   root, which is $_POST['webrel'] below the login folder. */
function rr_home()
{
    $rel = isset($_POST['webrel']) ? trim(str_replace('\\', '/', (string)$_POST['webrel']), '/') : '';
    $dir = rtrim(str_replace('\\', '/', __DIR__), '/');
    if ($rel === '') {
        return $dir;
    }
    $suffix = '/' . $rel;
    if (strlen($dir) <= strlen($suffix) || substr($dir, -strlen($suffix)) !== $suffix) {
        rr_json(409, array('error' => 'Web kök klasörü sunucudaki konumla eşleşmiyor (' . $dir . ')'));
    }
    return substr($dir, 0, -strlen($suffix));
}

function rr_relok($p)
{
    return strpos($p, "\0") === false && substr($p, 0, 1) !== '/' && !in_array('..', explode('/', $p), true);
}

function rr_stream_start($gzip)
{
    while (ob_get_level() > 0) {
        @ob_end_clean();
    }
    header('Content-Type: application/octet-stream');
    header('Cache-Control: no-store');
    header('X-Accel-Buffering: no');
    header('X-RR-Encoding: ' . ($gzip ? 'gzip' : 'plain'));
}

if ($action === 'where') {
    rr_json(200, array('home' => rr_home(), 'dir' => __DIR__));
}

/* list: one line per entry, paths relative to the login folder, URL-encoded
   (any byte is safe): "D path", "F size mtime path", "U path" (unreadable
   file), "L path" (symbolic link, not followed), "E path reason". Ends with
   "END". */
if ($action === 'list') {
    $home = rr_home();
    $gz = function_exists('deflate_init') ? deflate_init(ZLIB_ENCODING_GZIP, array('level' => 1)) : false;
    rr_stream_start($gz !== false);
    $RR_BUF = '';
    $starts = isset($_POST['dirs']) ? explode("\n", (string)$_POST['dirs']) : array('');
    foreach ($starts as $start) {
        $start = trim($start, '/');
        if (!rr_relok($start)) {
            rr_out('E ' . rawurlencode($start) . " gecersiz\n");
            continue;
        }
        $stack = array(array($start, 0));
        while ($stack) {
            $item = array_pop($stack);
            $rel = $item[0];
            $abs = $rel === '' ? $home : $home . '/' . $rel;
            $dh = @opendir($abs);
            if ($dh === false) {
                rr_out('E ' . rawurlencode($rel) . ' ' . rawurlencode('PHP okuyamadı') . "\n");
                continue;
            }
            while (($n = readdir($dh)) !== false) {
                if ($n === '.' || $n === '..') {
                    continue;
                }
                $p = $rel === '' ? $n : $rel . '/' . $n;
                $a = $abs . '/' . $n;
                if (is_link($a)) {
                    rr_out('L ' . rawurlencode($p) . "\n");
                    continue;
                }
                $st = @stat($a);
                if ($st === false) {
                    rr_out('U ' . rawurlencode($p) . "\n");
                    continue;
                }
                $type = $st['mode'] & 0170000;
                if ($type === 0040000) {
                    rr_out('D ' . rawurlencode($p) . "\n");
                    if ($item[1] < 60) {
                        $stack[] = array($p, $item[1] + 1);
                    } else {
                        rr_out('E ' . rawurlencode($p) . ' ' . rawurlencode('çok derin') . "\n");
                    }
                } elseif ($type === 0100000) {
                    rr_out((is_readable($a) ? 'F ' . $st['size'] . ' ' . $st['mtime'] . ' ' : 'U ') . rawurlencode($p) . "\n");
                }
            }
            closedir($dh);
        }
    }
    rr_out("END\n", true);
    exit;
}

/* pack: streams the requested files (one URL-encoded path per line):
   "F size mtime path\n" + exactly size bytes + "\nK\n" (or "\nX\n" when the
   file shrank while being read and was padded), "E path\n" when it can't be
   opened; ends with "END\n". */
if ($action === 'pack') {
    $home = rr_home();
    rr_stream_start(false);
    $list = isset($_POST['files']) ? explode("\n", (string)$_POST['files']) : array();
    foreach ($list as $enc) {
        if ($enc === '') {
            continue;
        }
        $p = rawurldecode($enc);
        $a = $home . '/' . $p;
        $fh = ($p === '' || !rr_relok($p) || is_link($a)) ? false : @fopen($a, 'rb');
        if ($fh === false) {
            echo 'E ' . $enc . "\n";
            continue;
        }
        $st = fstat($fh);
        $left = $st['size'];
        echo 'F ' . $st['size'] . ' ' . $st['mtime'] . ' ' . $enc . "\n";
        while ($left > 0) {
            $chunk = fread($fh, $left > 1048576 ? 1048576 : $left);
            if ($chunk === false || $chunk === '') {
                break;
            }
            echo $chunk;
            $left -= strlen($chunk);
            @flush();
        }
        fclose($fh);
        $short = $left > 0;
        while ($left > 0) {
            $n = $left > 1048576 ? 1048576 : $left;
            echo str_repeat("\0", $n);
            $left -= $n;
        }
        echo $short ? "\nX\n" : "\nK\n";
        @flush();
    }
    echo "END\n";
    exit;
}

/* ---- databases ---- */
if ($action !== 'check' && $action !== 'dump') {
    rr_json(400, array('error' => 'Geçersiz işlem'));
}
if (!extension_loaded('mysqli')) {
    rr_json(500, array('error' => 'Bu hostingde PHP mysqli eklentisi yok'));
}

$host = isset($_POST['host']) ? (string)$_POST['host'] : 'localhost';
$port = isset($_POST['port']) ? (int)$_POST['port'] : 3306;
$name = isset($_POST['name']) ? (string)$_POST['name'] : '';
$db = mysqli_init();
@$db->options(MYSQLI_OPT_CONNECT_TIMEOUT, 15);
if (!@$db->real_connect($host, (string)$_POST['user'], (string)$_POST['pass'], $name, $port ? $port : 3306)) {
    rr_json(502, array('error' => 'MySQL bağlantısı kurulamadı: ' . mysqli_connect_error()));
}
if (!@$db->set_charset('utf8mb4')) {
    @$db->set_charset('utf8');
}
@$db->query("SET SESSION time_zone = '+00:00'");

if ($action === 'check') {
    $r = $db->query('SELECT COUNT(*), IFNULL(SUM(DATA_LENGTH + INDEX_LENGTH), 0) FROM information_schema.TABLES WHERE TABLE_SCHEMA = DATABASE()');
    $row = $r ? $r->fetch_row() : array(0, 0);
    rr_json(200, array('ok' => true, 'tables' => (int)$row[0], 'bytes' => (float)$row[1], 'version' => $db->server_info));
}

/* ---- dump: stream from here on ---- */
while (ob_get_level() > 0) {
    @ob_end_clean();
}
$gz = function_exists('deflate_init') ? deflate_init(ZLIB_ENCODING_GZIP, array('level' => 6)) : false;
header('Content-Type: application/octet-stream');
header('Cache-Control: no-store');
header('X-Accel-Buffering: no');
header('X-RR-Encoding: ' . ($gz ? 'gzip' : 'plain'));

$RR_BUF = '';
function rr_out($s, $final = false)
{
    global $RR_BUF, $gz;
    $RR_BUF .= $s;
    if (strlen($RR_BUF) < 262144 && !$final) {
        return;
    }
    $data = $gz ? deflate_add($gz, $RR_BUF, $final ? ZLIB_FINISH : ZLIB_SYNC_FLUSH) : $RR_BUF;
    $RR_BUF = '';
    if ($data !== false && $data !== '') {
        echo $data;
        @flush();
    }
}

function rr_stop($msg)
{
    rr_out("\n-- RR-ERROR: " . str_replace(array("\r", "\n"), ' ', $msg) . "\n", true);
    exit;
}

function rr_q($n)
{
    return '`' . str_replace('`', '``', $n) . '`';
}

function rr_nodefiner($sql)
{
    return preg_replace('/\sDEFINER\s*=\s*(`[^`]*`|\'[^\']*\'|[^\s@]+)@(`[^`]*`|\'[^\']*\'|[^\s]+)/', '', $sql);
}

/* field kind: n = number, b = binary (hex), s = string */
function rr_kind($f)
{
    $num = array(MYSQLI_TYPE_TINY, MYSQLI_TYPE_SHORT, MYSQLI_TYPE_LONG, MYSQLI_TYPE_LONGLONG, MYSQLI_TYPE_INT24,
        MYSQLI_TYPE_FLOAT, MYSQLI_TYPE_DOUBLE, MYSQLI_TYPE_DECIMAL, MYSQLI_TYPE_NEWDECIMAL, MYSQLI_TYPE_YEAR);
    if (in_array($f->type, $num, true)) {
        return 'n';
    }
    if ($f->type === MYSQLI_TYPE_BIT) {
        return 'bit'; /* mysqlnd returns BIT as a decimal string, libmysqlclient as raw bytes */
    }
    if ($f->type === MYSQLI_TYPE_GEOMETRY) {
        return 'b';
    }
    if ($f->charsetnr == 63 && in_array($f->type, array(MYSQLI_TYPE_TINY_BLOB, MYSQLI_TYPE_MEDIUM_BLOB, MYSQLI_TYPE_LONG_BLOB,
            MYSQLI_TYPE_BLOB, MYSQLI_TYPE_STRING, MYSQLI_TYPE_VAR_STRING), true)) {
        return 'b';
    }
    return 's';
}

$info = $db->query('SELECT DATABASE(), VERSION()')->fetch_row();
rr_out("-- Remote Runner MySQL yedeği\n-- Veritabanı: " . $info[0] . "\n-- Sunucu: " . $info[1] . "\n-- Tarih: " . gmdate('Y-m-d H:i:s') . " UTC\n\n"
    . "/*!40101 SET NAMES utf8mb4 */;\n/*!40103 SET TIME_ZONE='+00:00' */;\n/*!40014 SET FOREIGN_KEY_CHECKS=0 */;\n"
    . "/*!40014 SET UNIQUE_CHECKS=0 */;\n/*!40101 SET SQL_MODE='NO_AUTO_VALUE_ON_ZERO' */;\n");

@$db->query('SET SESSION TRANSACTION ISOLATION LEVEL REPEATABLE READ');
@$db->query('START TRANSACTION /*!40100 WITH CONSISTENT SNAPSHOT */');

$tables = array();
$views = array();
$r = $db->query('SHOW FULL TABLES');
if (!$r) {
    rr_stop('Tablolar listelenemedi: ' . $db->error);
}
while ($row = $r->fetch_row()) {
    if (strtoupper($row[1]) === 'VIEW') {
        $views[] = $row[0];
    } else {
        $tables[] = $row[0];
    }
}

foreach ($tables as $t) {
    $q = rr_q($t);
    $c = $db->query('SHOW CREATE TABLE ' . $q);
    if (!$c) {
        rr_stop($t . ' tablosunun yapısı okunamadı: ' . $db->error);
    }
    $create = $c->fetch_row();
    rr_out("\n--\n-- Tablo: " . $t . "\n--\n\nDROP TABLE IF EXISTS " . $q . ";\n" . $create[1] . ";\n\n");

    /* generated columns can't be inserted: list the real ones */
    $cols = array();
    $gen = false;
    $cr = $db->query("SELECT COLUMN_NAME, EXTRA FROM information_schema.COLUMNS WHERE TABLE_SCHEMA = DATABASE() AND TABLE_NAME = '"
        . $db->real_escape_string($t) . "' ORDER BY ORDINAL_POSITION");
    if ($cr) {
        while ($cc = $cr->fetch_row()) {
            if (stripos((string)$cc[1], 'GENERATED') !== false) {
                $gen = true;
            } else {
                $cols[] = rr_q($cc[0]);
            }
        }
    }
    $colList = ($gen && $cols) ? ' (' . implode(',', $cols) . ')' : '';
    $sel = ($gen && $cols) ? implode(',', $cols) : '*';

    $res = $db->query('SELECT ' . $sel . ' FROM ' . $q, MYSQLI_USE_RESULT);
    if (!$res) {
        rr_stop($t . ' tablosu okunamadı: ' . $db->error);
    }
    $kinds = array();
    foreach ($res->fetch_fields() as $f) {
        $kinds[] = rr_kind($f);
    }
    $n = 0;
    $len = 0;
    while ($row = $res->fetch_row()) {
        $vals = array();
        foreach ($row as $i => $v) {
            if ($v === null) {
                $vals[] = 'NULL';
            } elseif ($kinds[$i] === 'n') {
                $vals[] = $v;
            } elseif ($kinds[$i] === 'bit') {
                $vals[] = ($v !== '' && strspn($v, '0123456789') === strlen($v)) ? $v : ($v === '' ? "''" : '0x' . bin2hex($v));
            } elseif ($kinds[$i] === 'b') {
                $vals[] = $v === '' ? "''" : '0x' . bin2hex($v);
            } else {
                $vals[] = "'" . $db->real_escape_string($v) . "'";
            }
        }
        $line = '(' . implode(',', $vals) . ')';
        rr_out($n === 0 ? 'INSERT INTO ' . $q . $colList . " VALUES\n" . $line : ",\n" . $line);
        $n++;
        $len += strlen($line);
        if ($len > 1000000) {
            rr_out(";\n");
            $n = 0;
            $len = 0;
        }
    }
    if ($n > 0) {
        rr_out(";\n");
    }
    $res->free();
    if ($db->errno) {
        rr_stop($t . ' tablosu okunurken hata: ' . $db->error);
    }
}

foreach ($views as $v) {
    $c = $db->query('SHOW CREATE VIEW ' . rr_q($v));
    if ($c && ($row = $c->fetch_row())) {
        rr_out("\nDROP TABLE IF EXISTS " . rr_q($v) . ";\nDROP VIEW IF EXISTS " . rr_q($v) . ";\n" . rr_nodefiner($row[1]) . ";\n");
    }
}

$r = $db->query('SHOW TRIGGERS');
if ($r) {
    $trs = array();
    while ($t = $r->fetch_assoc()) {
        $trs[] = $t['Trigger'];
    }
    foreach ($trs as $t) {
        $c = $db->query('SHOW CREATE TRIGGER ' . rr_q($t));
        $row = $c ? $c->fetch_assoc() : null;
        if ($row && !empty($row['SQL Original Statement'])) {
            rr_out("\nDROP TRIGGER IF EXISTS " . rr_q($t) . ";\nDELIMITER ;;\n" . rr_nodefiner($row['SQL Original Statement']) . ";;\nDELIMITER ;\n");
        }
    }
}

foreach (array('PROCEDURE' => 'Create Procedure', 'FUNCTION' => 'Create Function') as $kind => $col) {
    $r = $db->query('SHOW ' . $kind . ' STATUS WHERE Db = DATABASE()');
    if (!$r) {
        continue;
    }
    $names = array();
    while ($p = $r->fetch_assoc()) {
        $names[] = $p['Name'];
    }
    foreach ($names as $p) {
        $c = $db->query('SHOW CREATE ' . $kind . ' ' . rr_q($p));
        $row = $c ? $c->fetch_assoc() : null;
        if ($row && !empty($row[$col])) {
            rr_out("\nDROP " . $kind . ' IF EXISTS ' . rr_q($p) . ";\nDELIMITER ;;\n" . rr_nodefiner($row[$col]) . ";;\nDELIMITER ;\n");
        }
    }
}

@$db->query('COMMIT');
rr_out("\n/*!40014 SET FOREIGN_KEY_CHECKS=1 */;\n/*!40014 SET UNIQUE_CHECKS=1 */;\n\n-- Dump completed " . gmdate('Y-m-d H:i:s') . " UTC\n", true);
exit;
