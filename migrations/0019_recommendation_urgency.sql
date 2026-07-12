-- 0019_recommendation_urgency.sql — BRAIN_V2_PLAN S1 (checkpoint a).
--
-- Urgency tier on recommendations: do_now | today | this_week. Deterministic
-- defaults are assigned per capability in the engine (rankFindings); checkpoint
-- (b)'s chief-of-staff synthesis refines them. Additive + idempotent; existing
-- rows get the mildest tier.

alter table recommendations add column if not exists urgency text not null default 'this_week';
