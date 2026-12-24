-- What people were told about work nobody waits for any more, or that somebody else
-- has by now, is read; from now on it is marked as the work goes on (SettleNotifications).
CREATE INDEX IF NOT EXISTS cm_notification_link ON cm_notification (tenant_id, (data->>'link')) WHERE NOT read;
UPDATE cm_notification n SET read = true FROM cm_work w
  WHERE w.tenant_id = n.tenant_id AND w.id = substring(n.data->>'link' FROM '/work/([^/?#]+)$') AND NOT n.read
    AND (n.data->>'kind' = 'queue' AND w.status <> 'open'
      OR n.data->>'kind' = 'assigned' AND w.assignee IS DISTINCT FROM n.usr
      OR n.data->>'kind' IN ('assigned', 'escalated') AND w.status NOT IN ('open', 'claimed'));
