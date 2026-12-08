package io.westlakehive.iam;

import java.util.LinkedHashMap;
import java.util.Map;

public final class CheckRequest {
    public String userId;
    public String platform;
    public String action;
    public Resource resource = new Resource();

    public CheckRequest() {}

    public CheckRequest(String userId, String platform, String action) {
        this.userId = userId;
        this.platform = platform;
        this.action = action;
    }

    public Map<String, Object> toJson() {
        Map<String, Object> out = new LinkedHashMap<>();
        out.put("user_id", userId);
        out.put("platform", platform);
        out.put("action", action);
        Map<String, Object> res = new LinkedHashMap<>();
        res.put("type", resource.type == null ? "" : resource.type);
        res.put("id", resource.id == null ? "" : resource.id);
        out.put("resource", res);
        return out;
    }

    public static final class Resource {
        public String type = "";
        public String id = "";
    }
}
