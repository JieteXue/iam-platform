JAVAC ?= javac
JAVA ?= java

build:
	mkdir -p out
	$(JAVAC) -d out $(shell find src/main/java -name '*.java')

test: build
	mkdir -p out-test
	$(JAVAC) -cp out -d out-test $(shell find src/test/java -name '*.java')
	$(JAVA) -cp out:out-test io.westlakehive.iam.IamClientTest
