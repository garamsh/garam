-- The app no longer sets mvmd up (ADR-0263 is gone): it runs no
-- mvmctl setup and keeps no record of what one came to.
DROP TABLE mvmd_host;
