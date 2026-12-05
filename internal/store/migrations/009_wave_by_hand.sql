-- A wave of one, someone an admin let in by hand. The valve never reads it
-- as its last wave, so it doesn't size the next one.
alter table wave add column by_hand boolean not null default false;
