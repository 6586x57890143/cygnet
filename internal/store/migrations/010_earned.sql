-- earned is what a member earned in a server by its layout's rules
-- (internal/earn): invites on top of its allowance, when the last came,
-- and the roles cygnet gave them by a rule, the only ones she takes away.
create table earned (
	guild_id bigint      not null,
	user_id  bigint      not null,
	invites  int         not null default 0,
	last_at  timestamptz,
	roles    text[]      not null default '{}',
	primary key (guild_id, user_id)
);
