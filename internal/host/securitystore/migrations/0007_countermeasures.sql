-- The countermeasures that qhost proposes for a suspicion, each once: an action of the host administration with its
-- arguments as a JSON list. proposal is the ID of its proposal, empty while it waits to be made and '-' when the
-- action does not take it. The row stays when the proposal was decided, so it is not proposed again.
CREATE TABLE countermeasure (
	id INTEGER PRIMARY KEY AUTOINCREMENT,
	suspicion INTEGER NOT NULL,
	action TEXT NOT NULL,
	args TEXT NOT NULL,
	proposal TEXT NOT NULL DEFAULT '',
	UNIQUE (suspicion, action, args)
);
