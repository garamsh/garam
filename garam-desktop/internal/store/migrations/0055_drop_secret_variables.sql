-- No route gives a bot a secret's value as an environment variable
-- (ADR-0324): a bot holds a stand-in that the PC's egress gateway or the
-- hub puts the value in for, so the variables kept for one go.
DROP TABLE secret_variables;
