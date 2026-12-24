# Keep links to former plural commands and their subcommands working.
Jekyll::Hooks.register :site, :post_write do |site|
  site.collections.fetch("commands").docs.each do |command|
    target = File.basename(command.url)
    legacy = target.sub(/\Anais_(issue|member|user|app_label|app_file|app_issue|app_event|job_issue|job_event|cloudsql_user)(?=_|\.html\z)/, 'nais_\1s')
    next if legacy == target

    File.write(File.join(site.dest, legacy), <<~HTML)
      <!doctype html>
      <meta charset="utf-8">
      <meta http-equiv="refresh" content="0; url=#{target}">
      <link rel="canonical" href="#{target}">
      <title>Command renamed</title>
      <a href="#{target}">View the renamed command</a>
    HTML
  end
end
