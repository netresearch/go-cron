module github.com/lufox-digital/go-cron

go 1.26

toolchain go1.27.4

retract (
	v1.3.0 // Retraction-only release; use v0.6.x
	v1.2.0 // Erroneous version from inherited robfig/cron tag
)
