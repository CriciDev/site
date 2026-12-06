CREATE TABLE github_public_cache (
  repository TEXT PRIMARY KEY COLLATE NOCASE,
  payload_json TEXT NOT NULL DEFAULT '',
  fetched_at INTEGER NOT NULL DEFAULT 0,
  checked_at INTEGER NOT NULL DEFAULT 0,
  cycle_started_at INTEGER NOT NULL,
  next_attempt_at INTEGER NOT NULL,
  attempts INTEGER NOT NULL CHECK (attempts > 0),
  state TEXT NOT NULL DEFAULT 'pending'
    CHECK (state IN ('pending', 'ok', 'unavailable', 'throttled', 'hidden'))
);

INSERT INTO content_documents (kind, slug) VALUES ('project', 'site'), ('project', 'vagas');

INSERT INTO content_revisions (document_id, title, fields_json, state)
SELECT id, 'Site da comunidade', json_object(
  'summary', 'Portal público do Criciúma Devs com agenda, acervo e projetos da comunidade.',
  'objective', 'Reunir eventos, materiais e projetos abertos da comunidade do Sul de Santa Catarina em um só lugar.',
  'status', 'em-construcao',
  'technologies', 'Go, templ, HTMX, SQLite e Docker',
  'needs', 'Contribua com código, design, conteúdo ou revisão no repositório do site.',
  'repositories', 'CriciDev/site',
  'official', 'true'
), 'published'
FROM content_documents
WHERE kind = 'project' AND slug = 'site';

INSERT INTO content_revisions (document_id, title, fields_json, state)
SELECT id, 'Vagas', json_object(
  'summary', 'Projeto independente em construção para aproximar talentos e oportunidades da comunidade.',
  'objective', 'Construir uma plataforma para oportunidades na comunidade.',
  'status', 'em-construcao',
  'needs', 'Contribua com código e revisão nos repositórios do backend e do frontend.',
  'repositories', 'CriciDev/vagas-backend' || char(10) || 'CriciDev/vagas-frontend',
  'official', 'true'
), 'published'
FROM content_documents
WHERE kind = 'project' AND slug = 'vagas';

UPDATE content_documents
SET current_revision_id = (SELECT id FROM content_revisions WHERE document_id = content_documents.id),
    public_revision_id = (SELECT id FROM content_revisions WHERE document_id = content_documents.id),
    first_published_at = (SELECT created_at FROM content_revisions WHERE document_id = content_documents.id)
WHERE kind = 'project' AND slug IN ('site', 'vagas');

INSERT INTO content_audit (document_id, revision_id, action, reason, actor_id)
SELECT id, public_revision_id, 'publish', 'Projeto oficial registrado nas decisões da comunidade', 0
FROM content_documents
WHERE kind = 'project' AND slug IN ('site', 'vagas');
