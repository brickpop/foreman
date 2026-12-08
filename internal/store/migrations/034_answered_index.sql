-- Finding the messages that answer a tag (a post for the CEO answers one of
-- the CEO's) looks message_tags up by answered_by: indexed, a read costs its
-- page, not the whole history.
CREATE INDEX message_tags_answered ON message_tags (answered_by) WHERE answered_by IS NOT NULL;
