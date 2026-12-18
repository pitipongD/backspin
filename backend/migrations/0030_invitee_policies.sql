-- 0030: the invitee's side of an invitation (slice 57; T1-REQ-002, ADR-013, THREAT_MODEL T-03).
-- A person who is not yet in an organization must be able to see the invitations addressed to their VERIFIED email,
-- the name of the organization that sent them, and to mark one accepted. Three narrow policies and one column grant;
-- no SECURITY DEFINER function (so nothing here depends on the production owner role, owner decision 1), no policy on
-- memberships (accepting writes the membership through the existing policy, with the organization widened in code from
-- the invitation row the database just showed to this user), no DELETE.
--
-- What this does NOT do, stated plainly:
-- 1. Expiry is not checked here: a policy has no application clock. The code checks it with the injected time.
-- 2. The organizations policy exposes the whole organizations row of an inviting organization to the invitee at the SQL
--    level; the application selects display_name only. This is a third policy beyond the two the design named, and the
--    reason is that the invitee otherwise cannot be shown who invited them.
-- 3. It does not stop a bug in the application from inserting a membership into an organization it put in the
--    context; that is the existing trust model of memberships_insert (slices 15 and 44).
-- "Verified" means users.email_verified_at is set; users has no row-level security and backspin_app can read it.
-- Actor mode: the restrictive customer-actor policy of 0029 still denies every command for a player actor.
-- Forward-only: to withdraw it, a later migration drops the policies and revokes the grant.

CREATE POLICY invitations_invitee_select ON invitations FOR SELECT TO backspin_app
  USING (email_normalized = (SELECT u.email_normalized FROM users u
                             WHERE u.id = app.current_user_id() AND u.email_verified_at IS NOT NULL));

CREATE POLICY invitations_invitee_update ON invitations FOR UPDATE TO backspin_app
  USING (status = 'pending' AND email_normalized = (SELECT u.email_normalized FROM users u
                             WHERE u.id = app.current_user_id() AND u.email_verified_at IS NOT NULL))
  WITH CHECK (status = 'accepted' AND email_normalized = (SELECT u.email_normalized FROM users u
                             WHERE u.id = app.current_user_id() AND u.email_verified_at IS NOT NULL));

GRANT UPDATE (status) ON invitations TO backspin_app;

CREATE POLICY organizations_invitee_select ON organizations FOR SELECT TO backspin_app
  USING (id IN (SELECT i.organization_id FROM invitations i WHERE i.status = 'pending'));
