-- Preserve IDs and times while reducing legacy navigation to the public route patterns.
CREATE TEMP VIEW analytics_legacy_routes AS
WITH raw AS (
  SELECT 'event' AS source, id, path, type, target FROM events
  UNION ALL
  SELECT 'session', id, path, NULL, NULL FROM sessions
), cleaned AS (
  SELECT *, rtrim(substr(path, 1, min(instr(path || '?', '?'), instr(path || '#', '#')) - 1), '/') AS route
  FROM raw
), patterns(prefix, public_path) AS (
  VALUES ('/eventos/', '/eventos/:evento'), ('/galeria/midia/', '/galeria/midia/:registro'),
         ('/projetos/', '/projetos/:projeto'), ('/retrospectiva/', '/retrospectiva/:ano')
), candidates AS (
  SELECT cleaned.*, public_path, substr(route, length(prefix) + 1) AS segment
  FROM cleaned LEFT JOIN patterns ON instr(route, prefix) = 1
)
SELECT source, id,
  CASE
    WHEN route = '' AND substr(path, 1, 1) = '/' THEN '/'
    WHEN route IN ('/eventos', '/galeria', '/projetos', '/vagas', '/sobre', '/apoie', '/contato',
                   '/conduta', '/privacidade', '/ecossistema', '/conhecimento', '/colaboradores',
                   '/eventos/:evento', '/galeria/midia/:registro', '/projetos/:projeto', '/retrospectiva/:ano') THEN route
    WHEN route IN ('/eventos/sugerir', '/eventos/palestrar', '/projetos/sugerir') THEN ''
    WHEN segment GLOB '[a-z0-9]*' AND segment NOT GLOB '*[^a-z0-9-]*'
         AND segment NOT GLOB '*-' AND instr(segment, '--') = 0 THEN public_path
    ELSE ''
  END AS public_route,
  CASE
    WHEN type IS NOT 'click' THEN NULL
    WHEN target = 'whatsapp' OR target GLOB 'cta_join_*' THEN 'whatsapp'
    WHEN target IN ('github', 'cta_contributors_hero', 'cta_evento_sugerir')
         OR target GLOB 'cta_github_*' OR target GLOB 'cta_project_*' THEN 'github'
    WHEN target = 'registration' THEN 'registration'
    ELSE 'other'
  END AS public_target
FROM candidates;

UPDATE events AS e SET path = routes.public_route, target = routes.public_target,
    label = NULL, referrer = NULL, metadata_json = NULL
FROM analytics_legacy_routes AS routes
WHERE routes.source = 'event' AND routes.id = e.id
  AND (e.path IS NOT routes.public_route OR e.target IS NOT routes.public_target
       OR e.label IS NOT NULL OR e.referrer IS NOT NULL OR e.metadata_json IS NOT NULL);

UPDATE sessions AS s SET path = routes.public_route, referrer = NULL, user_agent = NULL
FROM analytics_legacy_routes AS routes
WHERE routes.source = 'session' AND routes.id = s.id
  AND (s.path IS NOT routes.public_route OR s.referrer IS NOT NULL OR s.user_agent IS NOT NULL);

DROP VIEW analytics_legacy_routes;
