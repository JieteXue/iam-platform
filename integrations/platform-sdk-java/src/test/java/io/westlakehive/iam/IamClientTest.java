package io.westlakehive.iam;

import com.sun.net.httpserver.HttpServer;
import java.net.InetSocketAddress;
import java.nio.charset.StandardCharsets;
import java.util.List;
import java.util.concurrent.atomic.AtomicInteger;

public final class IamClientTest {
    public static void main(String[] args) throws Exception {
        AtomicInteger tokenCalls = new AtomicInteger();
        AtomicInteger checkCalls = new AtomicInteger();
        HttpServer server = HttpServer.create(new InetSocketAddress("127.0.0.1", 0), 0);
        server.createContext("/token", exchange -> {
            tokenCalls.incrementAndGet();
            byte[] out = "{\"access_token\":\"tok\",\"expires_in\":300}".getBytes(StandardCharsets.UTF_8);
            exchange.getResponseHeaders().add("Content-Type", "application/json");
            exchange.sendResponseHeaders(200, out.length);
            exchange.getResponseBody().write(out);
            exchange.close();
        });
        server.createContext("/api/v1/authorization/check", exchange -> {
            checkCalls.incrementAndGet();
            String auth = exchange.getRequestHeaders().getFirst("Authorization");
            if (!"Bearer tok".equals(auth)) {
                throw new AssertionError("unexpected Authorization: " + auth);
            }
            byte[] out = ("{\"allowed\":true,\"decision_id\":\"d-1\",\"user_id\":\"u\","
                    + "\"platform\":\"teaching\",\"resource_type\":\"\",\"resource_id\":\"\","
                    + "\"action\":\"course.view\",\"reason\":\"ok\",\"policy_version\":1,"
                    + "\"sources\":[{\"type\":\"GROUP\",\"binding_id\":\"b\",\"group_name\":\"研发人员\","
                    + "\"role_code\":\"admin\",\"role_name\":\"管理员\",\"scope_type\":\"GLOBAL\"}]}")
                    .getBytes(StandardCharsets.UTF_8);
            exchange.getResponseHeaders().add("Content-Type", "application/json");
            exchange.sendResponseHeaders(200, out.length);
            exchange.getResponseBody().write(out);
            exchange.close();
        });
        server.start();
        String base = "http://127.0.0.1:" + server.getAddress().getPort();
        try {
            ClientCredentials creds = new ClientCredentials(base + "/token", "platform-a-api", "secret");
            IamClient client = new IamClient(base, creds);
            Decision decision = client.check(new CheckRequest("u", "teaching", "course.view"));
            assert decision.allowed;
            assert "d-1".equals(decision.decisionId);
            assert decision.sources.size() == 1 && "研发人员".equals(decision.sources.get(0).groupName);

            client.check(new CheckRequest("u", "teaching", "course.view"));
            assert tokenCalls.get() == 1 : "token should be cached";
            assert checkCalls.get() == 2;

            List<Decision> batch = client.checkBatch(List.of(
                    new CheckRequest("u", "teaching", "course.view"),
                    new CheckRequest("u", "teaching", "course.create")));
            assert batch.size() == 2;
            System.out.println("java sdk tests passed");
        } finally {
            server.stop(0);
        }
    }
}
