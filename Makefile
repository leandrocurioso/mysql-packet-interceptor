.PHONY: build run test deps docker-up docker-down clean
 
build:
	go build -o bin/dbproxy ./cmd/dbproxy
 
run: build
	./bin/dbproxy --config config.yaml
 
deps:
	go mod tidy
	go mod download
 
docker-up:
	docker-compose up -d
 
docker-down:
	docker-compose down -v
 
test:
	go test -v -count=1 ./tests/... 
 
ci: deps docker-up test docker-down

clean:
	rm -rf bin/
