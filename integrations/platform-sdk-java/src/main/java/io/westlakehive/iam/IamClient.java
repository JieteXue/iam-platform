package io.westlakehive.iam;

import java.net.URI;
import java.net.http.HttpClient;
import java.net.http.HttpRequest;
import java.net.http.HttpResponse;
import java.time.Duration;
import java.util.ArrayList;
import java.util.LinkedHashMap;
import java.util.List;
import java.util.Map;

public final class IamClient {
    private final String baseUrl;
    private final HttpClient http;
    private final TokenSource tokenSource;

    public IamClient(String baseUrl) {
        this(baseUrl, null);
    }

    public IamClient(String baseUrl, TokenSource tokenSource) {
        this(baseUrl, tokenSource, HttpClient.newBuilder().connectTimeout(Duration.ofSeconds(10)).build());
    }

    public IamClient(String baseUrl, TokenSource tokenSource, HttpClient http) {
        this.baseUrl = baseUrl.replaceAll("/+$", "");
        this.tokenSource = tokenSource;
        this.http = http;
    }

    public Decision check(CheckRequest request) throws Exception {
        return parseDecision(post("/api/v1/authorization/check", request.toJson()));
    }

    @SuppressWarnings("unchecked")
    public List<Decision> checkBatch(List<CheckRequest> requests) throws Exception {
        if (requests.isEmpty()) throw new IllegalArgumentException("at least one check is required");
        if (requests.size() > 100) throw new IllegalArgumentException("at most 100 checks per batch");
        List<Object> checks = new ArrayList<>();
        for (CheckRequest request : requests) checks.add(request.toJson());
        Map<String, Object> body = new LinkedHashMap<>();
        body.put("checks", checks);
        Map<String, Object> response = post("/api/v1/authorization/check-batch", body);
        List<Decision> out = new ArrayList<>();
        Object items = response.get("items");
        if (items instanceof List) {
            for (Object item : (List<Object>) items) {
                if (item instanceof Map) out.add(Decision.fromJson((Map<String, Object>) item));
            }
        }
        return out;
    }

    private Decision parseDecision(Map<String, Object> body) {
        return Decision.fromJson(body);
    }

    private Map<String, Object> post(String path, Object body) throws Exception {
        HttpRequest.Builder builder = HttpRequest.newBuilder(URI.create(baseUrl + path))
                .timeout(Duration.ofSeconds(15))
                .header("Content-Type", "application/json")
                .POST(HttpRequest.BodyPublishers.ofString(Json.stringify(body)));
        if (tokenSource != null) {
            String token = tokenSource.getToken();
            if (token != null && !token.isEmpty()) builder.header("Authorization", "Bearer " + token);
        }
        HttpResponse<String> response = http.send(builder.build(), HttpResponse.BodyHandlers.ofString());
        Map<String, Object> parsed;
        try {
            parsed = Json.parseObject(response.body());
        } catch (RuntimeException e) {
            throw new IamApiException(response.statusCode(), "", response.body());
        }
        if (response.statusCode() < 200 || response.statusCode() >= 300) {
            @SuppressWarnings("unchecked")
            Map<String, Object> error = parsed.get("error") instanceof Map
                    ? (Map<String, Object>) parsed.get("error") : Map.of();
            throw new IamApiException(response.statusCode(),
                    String.valueOf(error.getOrDefault("code", "")),
                    String.valueOf(error.getOrDefault("message", response.body())));
        }
        return parsed;
    }

    public static final class IamApiException extends RuntimeException {
        public final int statusCode;
        public final String code;

        IamApiException(int statusCode, String code, String message) {
            super(message);
            this.statusCode = statusCode;
            this.code = code;
        }
    }
}
