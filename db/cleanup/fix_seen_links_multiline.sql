-- cleanup/fix_seen_links_multiline.sql — repair crt.sh SAN blobs stored as URLs
--
-- crt.sh returns all SANs of a certificate in one newline-joined string.
-- The Go client used to store that blob as a single seen_links.url, which
-- caused instant invalid-URL failures, "duplicate" candidates and thousands
-- of bare hostnames in the scrape log. The client now splits on newlines;
-- this script repairs rows already in the database. Review the preview first.

BEGIN;

-- 1. Preview.
SELECT status, COUNT(*) AS blobs
FROM seen_links
WHERE url LIKE '%' || chr(10) || '%'
GROUP BY status
ORDER BY blobs DESC;

-- 2. Recover the hostnames hidden inside each blob.
INSERT INTO seen_links (url, source, status)
SELECT DISTINCT
       CASE WHEN btrim(part) ~ '^https?://' THEN btrim(part)
            ELSE 'https://' || btrim(part) END,
       source,
       'pending'
FROM seen_links,
     unnest(string_to_array(url, chr(10))) AS part
WHERE url LIKE '%' || chr(10) || '%'
  AND btrim(part) <> ''
  AND btrim(part) !~ '\s'
  AND btrim(part) NOT LIKE '*%'
  AND btrim(part) ~ '\.(ac|edu)\.bd$'
ON CONFLICT (url) DO NOTHING;

-- 3. Drop the corrupted blobs (their hostnames now exist as rows above).
DELETE FROM seen_links
WHERE url LIKE '%' || chr(10) || '%';

COMMIT;
