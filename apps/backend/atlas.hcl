env "local" {
  dev = "docker+postgres://public.ecr.aws/docker/library/postgres:16-alpine/dev"
  migration {
    dir = "file://migrations"
  }
}
