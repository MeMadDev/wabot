-- 0013_intel_care_agent.sql — add a "Customer Care" specialist to the Brain's default
-- roster. Black-box testing showed the Brain never acted on customers waiting for a
-- reply or on complaints (the highest-value, most urgent actions). This agent owns
-- those. Additive + idempotent (on conflict do nothing).

insert into intel_agents (slug, name, description, skill_prompt, model_tier, data_scope, position) values
 ('care','Customer Care',
  'Replies to waiting customers and makes unhappy customers happy.',
  'You look after customer happiness for a small business. From the data, find two things and act on them FIRST, before any marketing: (1) customers who are waiting for a reply — they asked something and nobody answered yet; these are people ready to buy, so replying quickly often wins a sale today. (2) customers who left a low rating or complaint — reach out, say sorry, and make it right to protect the shop''s good name. Only raise these if the numbers actually show people waiting or unhappy. Keep it warm and human.',
  'smart','customers',5)
on conflict (slug) do nothing;
