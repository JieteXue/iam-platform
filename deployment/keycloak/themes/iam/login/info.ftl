<#import "template.ftl" as layout>
<@layout.registrationLayout displayMessage=false; section>
    <#if section = "header">
        <#if messageHeader??>
            ${kcSanitize(msg("${messageHeader}"))?no_esc}
        <#else>
            ${msg("iamInfoTitle")}
        </#if>
    <#elseif section = "form">
        <div class="iam-verify iam-verify--plain">
            <p class="iam-verify__lede">${message.summary}</p>
            <p class="iam-verify__hint">
                <#if pageRedirectUri?has_content>
                    <a href="${pageRedirectUri}">${kcSanitize(msg("backToApplication"))?no_esc}</a>
                <#elseif actionUri?has_content>
                    <a href="${actionUri}">${kcSanitize(msg("proceedWithAction"))?no_esc}</a>
                <#elseif (client.baseUrl)?has_content>
                    <a href="${client.baseUrl}">${kcSanitize(msg("backToApplication"))?no_esc}</a>
                </#if>
            </p>
        </div>
    </#if>
</@layout.registrationLayout>
