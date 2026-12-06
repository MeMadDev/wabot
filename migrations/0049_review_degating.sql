-- 0049 — Reviews de-gating (additive, idempotent). Routing customers by star
-- rating (happy → Google, unhappy → private) is review gating and violates Google's
-- review policy. The customer now explicitly chooses Google or private feedback.

-- 1. Allow rating 0 ("no stars given") so private feedback can be sent without a
--    star tap. 0 is excluded from the average in code. Same constraint name and
--    range as rank-on-google's 0041, so either file running first is harmless.
alter table reputation_responses
    drop constraint if exists reputation_responses_rating_check;

alter table reputation_responses
    add constraint reputation_responses_rating_check check (rating between 0 and 5);

-- 2. Meera's package-reviews template (set by 0043/0044 — never edit those) no
--    longer promises rating-based routing. Targeted: only that one element's
--    response changes, in the live templates and any unpublished draft.
--    Source: bots/smartseller-assistant/templates.yaml.
update bots
   set templates = (
       select jsonb_agg(case when e->>'name' = 'package-reviews'
                             then jsonb_set(e, '{response}', to_jsonb($copy$Google Reviews is coming soon. When it launches you'll get:
• A scan-to-review QR stand for your counter, bills or deliveries
• Customers scan and tap stars — no app, no typing
• A review page branded to your business — your name, your look
• Every customer is invited to post on Google, with a ready-drafted review that matches their rating
• Anyone can choose to send you private feedback instead
• You choose which reviews appear on your website
• Every rating tracked in your dashboard, next to your chats and orders
Live today: WhatsApp AI — start free at https://app.smartseller.in/signup$copy$::text))
                             else e end order by ord)
         from jsonb_array_elements(templates) with ordinality as t(e, ord))
 where id = 'smartseller-assistant'
   and jsonb_typeof(templates) = 'array'
   and exists (select 1 from jsonb_array_elements(templates) e
                where e->>'name' = 'package-reviews' and e->>'response' like '%(4–5★)%');

update bots
   set draft_templates = (
       select jsonb_agg(case when e->>'name' = 'package-reviews'
                             then jsonb_set(e, '{response}', to_jsonb($copy$Google Reviews is coming soon. When it launches you'll get:
• A scan-to-review QR stand for your counter, bills or deliveries
• Customers scan and tap stars — no app, no typing
• A review page branded to your business — your name, your look
• Every customer is invited to post on Google, with a ready-drafted review that matches their rating
• Anyone can choose to send you private feedback instead
• You choose which reviews appear on your website
• Every rating tracked in your dashboard, next to your chats and orders
Live today: WhatsApp AI — start free at https://app.smartseller.in/signup$copy$::text))
                             else e end order by ord)
         from jsonb_array_elements(draft_templates) with ordinality as t(e, ord))
 where id = 'smartseller-assistant'
   and jsonb_typeof(draft_templates) = 'array'
   and exists (select 1 from jsonb_array_elements(draft_templates) e
                where e->>'name' = 'package-reviews' and e->>'response' like '%(4–5★)%');
