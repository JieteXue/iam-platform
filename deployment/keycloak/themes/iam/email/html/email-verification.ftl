<#import "template.ftl" as layout>
<@layout.emailLayout>
<#assign portal = properties.iamPortalUrl!"https://iam.example.com">
<#assign target = portal + "/#/verify?u=" + (user.username)?url("UTF-8") + "&next=" + link?url("UTF-8")>
<p>${msg("iamVerifyIntro", realmName)}</p>
<p>${msg("iamVerifyConfirm")}</p>
<p><a href="${target}">${msg("iamVerifyAction")}</a></p>
<p>${msg("iamVerifyExpiry", linkExpirationFormatter(linkExpiration))}</p>
</@layout.emailLayout>
