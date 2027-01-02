variable "dev_url" {
  type    = string
  default = "docker+postgres://public.ecr.aws/docker/library/postgres:16-alpine/dev"
}

env "local" {
  dev = var.dev_url
  migration {
    dir = "file://migrations"
  }
}
