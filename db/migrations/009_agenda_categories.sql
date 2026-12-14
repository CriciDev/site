INSERT INTO content_documents (kind, slug) VALUES
  ('category', 'meetup'), ('category', 'palestra'), ('category', 'workshop'),
  ('category', 'hackathon'), ('category', 'grupo-de-estudo'), ('category', 'encontro-informal');

INSERT INTO content_revisions (document_id, title, state)
SELECT id, CASE slug
  WHEN 'meetup' THEN 'Meetup'
  WHEN 'palestra' THEN 'Palestra'
  WHEN 'workshop' THEN 'Workshop'
  WHEN 'hackathon' THEN 'Hackathon'
  WHEN 'grupo-de-estudo' THEN 'Grupo de estudo'
  WHEN 'encontro-informal' THEN 'Encontro informal'
END, 'published'
FROM content_documents WHERE kind = 'category' AND slug IN (
  'meetup', 'palestra', 'workshop', 'hackathon', 'grupo-de-estudo', 'encontro-informal'
);

UPDATE content_documents
SET current_revision_id = (SELECT id FROM content_revisions WHERE document_id = content_documents.id),
    public_revision_id = (SELECT id FROM content_revisions WHERE document_id = content_documents.id)
WHERE kind = 'category' AND slug IN (
  'meetup', 'palestra', 'workshop', 'hackathon', 'grupo-de-estudo', 'encontro-informal'
);
