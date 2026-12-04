resource "frostmoln_mysql_read_replica" "reader" {
  instance_id = frostmoln_mysql_instance.main.id
  name        = "mysql-reader-1"

  # Resource tags: your own metadata for search and filtering. Merged with
  # the provider's default_tags; changing them updates in place.
  tags = {
    env = "prod"
  }

  # When the platform may update the replica, on its own schedule (never its primary's), such as moving it onto a newer platform
  # image (image_version). Omit the block for the default: nightly 02:00-03:00
  # Europe/Stockholm. Removing it later keeps the stored window.
  maintenance_window = {
    mode       = "nightly"
    start_time = "01:00"
  }
}

output "mysql_reader_endpoint" {
  value = "${frostmoln_mysql_read_replica.reader.private_ip}:${frostmoln_mysql_read_replica.reader.port}"
}

# A replica has its own hostname and certificate (VERIFY_IDENTITY against it),
# and its primary's require_tls.
output "mysql_reader_hostname" {
  value = frostmoln_mysql_read_replica.reader.tls_enabled ? frostmoln_mysql_read_replica.reader.hostname : null
}
