CREATE UNIQUE INDEX IF NOT EXISTS pull_requests_repo_number_idx ON pull_requests (repo, number);

CREATE TABLE IF NOT EXISTS usecase_drafts (
  id uuid PRIMARY KEY,
  owner_id uuid NOT NULL REFERENCES principals(id),
  name text NOT NULL,
  document text NOT NULL,
  created_at timestamptz NOT NULL DEFAULT now()
);
