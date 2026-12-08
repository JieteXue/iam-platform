<#ftl output_format="plainText">
<#assign portal = properties.iamPortalUrl!"https://iam.example.com">
<#assign target = portal + "/#/verify?u=" + (user.username)?url("UTF-8") + "&next=" + link?url("UTF-8")>
${msg("iamVerifyIntro", realmName)}

${msg("iamVerifyConfirm")}

${target}

${msg("iamVerifyExpiry", linkExpirationFormatter(linkExpiration))}
