package io.westlakehive.iam;

import java.util.ArrayList;
import java.util.List;
import java.util.Map;

public final class Decision {
    public boolean allowed;
    public String decisionId;
    public String userId;
    public String platform;
    public String resourceType;
    public String resourceId;
    public String action;
    public String reason;
    public int policyVersion;
    public List<Source> sources = new ArrayList<>();

    @SuppressWarnings("unchecked")
    static Decision fromJson(Map<String, Object> map) {
        Decision d = new Decision();
        d.allowed = Boolean.TRUE.equals(map.get("allowed"));
        d.decisionId = str(map.get("decision_id"));
        d.userId = str(map.get("user_id"));
        d.platform = str(map.get("platform"));
        d.resourceType = str(map.get("resource_type"));
        d.resourceId = str(map.get("resource_id"));
        d.action = str(map.get("action"));
        d.reason = str(map.get("reason"));
        d.policyVersion = map.get("policy_version") instanceof Number ? ((Number) map.get("policy_version")).intValue() : 0;
        Object sources = map.get("sources");
        if (sources instanceof List) {
            for (Object item : (List<Object>) sources) {
                if (item instanceof Map) {
                    d.sources.add(Source.fromJson((Map<String, Object>) item));
                }
            }
        }
        return d;
    }

    private static String str(Object value) {
        return value == null ? "" : String.valueOf(value);
    }

    public static final class Source {
        public String type;
        public String bindingId;
        public String groupId;
        public String groupName;
        public String roleCode;
        public String roleName;
        public String scopeType;
        public String scopeId;

        static Source fromJson(Map<String, Object> map) {
            Source s = new Source();
            s.type = str(map.get("type"));
            s.bindingId = str(map.get("binding_id"));
            s.groupId = str(map.get("group_id"));
            s.groupName = str(map.get("group_name"));
            s.roleCode = str(map.get("role_code"));
            s.roleName = str(map.get("role_name"));
            s.scopeType = str(map.get("scope_type"));
            s.scopeId = str(map.get("scope_id"));
            return s;
        }

        private static String str(Object value) {
            return value == null ? "" : String.valueOf(value);
        }
    }
}
