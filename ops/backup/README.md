# Database backups

Cron on the owner's computer saves one copy of the whole database a day to `~/backups/pennywise`. Uploaded bills and receipts are in the database, so they are included.

- `backup.sh` runs every hour and stops at once if today's copy exists, so a day still gets its copy if the computer was off for part of it. It reads each new copy back in full before counting it.
- Kept: the newest 14, then the newest of each of 8 weeks and 12 months.
- Results are in `~/backups/pennywise/backup.log`. A desktop notice appears when no copy has worked for a day and a half.

The copies aren't encrypted and hold everything, emails included. Don't put them in a synced folder. They are also on one computer only: losing it and Railway together loses the data.

## Set up

`ops/backup/install.sh <Railway project ID>` reads the database's address from Railway into `~/.config/pennywise/backup.env`, adds the cron line and makes the first copy. Run it again after changing `backup.sh` or the database password.

Keep `LLM_CREDENTIALS_KEY` and the mail credentials key from Railway in a password manager. Saved AI keys, mailbox logins and statement passwords can't be opened without them, and they aren't in the copy.

## Restore

`ops/backup/restore.sh <file>` restores into a new local container and prints the row counts and address. It can't overwrite an existing database. Try it every few months.

To recover the live database, restore into a new empty PostgreSQL 18 database with pgvector and the `pennywise_agent_ro` and `pennywise_agent` roles, check it, then point the services at it.

To stop: `crontab -e` and delete the `pennywise-backup` line.
