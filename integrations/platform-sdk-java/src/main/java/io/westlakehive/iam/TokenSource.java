package io.westlakehive.iam;

public interface TokenSource {
    String getToken() throws Exception;
}
